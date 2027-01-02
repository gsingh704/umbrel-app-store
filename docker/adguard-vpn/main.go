package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const appVersion = "0.1.3"

var (
	ansiRe     = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	urlRe      = regexp.MustCompile(`https://[^\s"'<>]+`)
	codeRe     = regexp.MustCompile(`(?:user_code=|code[:\s]+)([A-Za-z0-9-]{4,})`)
	safeLocRe  = regexp.MustCompile(`^[a-zA-Z0-9 .,'()_-]{1,64}$`)
	cliBinPath = "adguardvpn-cli"
)

type loginState struct {
	mu      sync.Mutex
	running bool
	url     string
	code    string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	output  []string
	errMsg  string
}

var (
	login            = &loginState{}
	logsMu           sync.Mutex
	appLogs          []string
	socksBackendPort = "1081"
	relayEnabled     = false
)

func addLog(line string) {
	line = strings.TrimSpace(stripANSI(line))
	if line == "" {
		return
	}
	log.Println(line)
	logsMu.Lock()
	defer logsMu.Unlock()
	ts := time.Now().Format("15:04:05")
	appLogs = append(appLogs, fmt.Sprintf("[%s] %s", ts, line))
	if len(appLogs) > 120 {
		appLogs = appLogs[len(appLogs)-120:]
	}
}

func getLogs() []string {
	logsMu.Lock()
	defer logsMu.Unlock()
	out := make([]string, len(appLogs))
	copy(out, appLogs)
	return out
}

func stripANSI(s string) string {
	return ansiRe.ReplaceAllString(s, "")
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func runCLI(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, cliBinPath, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := strings.TrimSpace(stripANSI(buf.String()))
	return out, err
}

func startTCPRelay(listenAddr, targetAddr string) {
	go func() {
		ln, err := net.Listen("tcp", listenAddr)
		if err != nil {
			addLog("SOCKS5 relay listen error on " + listenAddr + ": " + err.Error())
			return
		}
		addLog("SOCKS5 LAN relay listening on " + listenAddr + " -> " + targetAddr)
		for {
			src, err := ln.Accept()
			if err != nil {
				addLog("SOCKS5 relay accept error: " + err.Error())
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				dst, err := net.DialTimeout("tcp", targetAddr, 5*time.Second)
				if err != nil {
					return
				}
				defer dst.Close()
				go func() {
					_, _ = io.Copy(dst, c)
					_ = dst.Close()
				}()
				_, _ = io.Copy(c, dst)
			}(src)
		}
	}()
}

func applyStartupConfig() {
	mode := strings.ToUpper(envOr("ADGUARD_MODE", "SOCKS"))
	if mode != "SOCKS" && mode != "TUN" {
		mode = "SOCKS"
	}
	socksPort := envOr("ADGUARD_SOCKS_PORT", "1081")
	socksUser := strings.TrimSpace(os.Getenv("ADGUARD_SOCKS_USER"))
	socksPass := strings.TrimSpace(os.Getenv("ADGUARD_SOCKS_PASS"))
	proto := strings.ToLower(envOr("ADGUARD_PROTOCOL", "auto"))

	_, _ = runCLI(10*time.Second, "config", "set-show-hints", "off")
	_, _ = runCLI(10*time.Second, "config", "set-show-notifications", "off")
	if mode == "SOCKS" {
		_, _ = runCLI(10*time.Second, "config", "set-change-system-dns", "off")
	}
	if out, err := runCLI(10*time.Second, "config", "set-mode", mode); err != nil {
		addLog("set-mode error: " + out)
	}
	if socksUser != "" && socksPass != "" {
		socksBackendPort = socksPort
		relayEnabled = false
		if out, err := runCLI(10*time.Second, "config", "set-socks-port", socksPort); err != nil {
			addLog("set-socks-port error: " + out)
		}
		if out, err := runCLI(10*time.Second, "config", "set-socks-username", socksUser); err != nil {
			addLog("set-socks-username error: " + out)
		}
		if out, err := runCLI(10*time.Second, "config", "set-socks-password", socksPass); err != nil {
			addLog("set-socks-password error: " + out)
		}
		if out, err := runCLI(10*time.Second, "config", "set-socks-host", "0.0.0.0"); err != nil {
			addLog("set-socks-host error: " + out)
		}
		addLog("Configured authenticated SOCKS5 on 0.0.0.0:" + socksPort)
	} else {
		pNum, err := strconv.Atoi(socksPort)
		if err != nil || pNum <= 0 || pNum >= 65535 {
			pNum = 1081
			socksPort = "1081"
		}
		internalPort := strconv.Itoa(pNum + 1)
		socksBackendPort = internalPort
		relayEnabled = true
		_, _ = runCLI(10*time.Second, "config", "clear-socks-auth")
		if out, err := runCLI(10*time.Second, "config", "set-socks-host", "127.0.0.1"); err != nil {
			addLog("set-socks-host error: " + out)
		}
		if out, err := runCLI(10*time.Second, "config", "set-socks-port", internalPort); err != nil {
			addLog("set-socks-port error: " + out)
		}
		startTCPRelay("0.0.0.0:"+socksPort, "127.0.0.1:"+internalPort)
		addLog("Auto-exposed SOCKS5 on 0.0.0.0:" + socksPort + " via internal relay -> 127.0.0.1:" + internalPort)
	}
	if proto == "auto" || proto == "http2" || proto == "quic" {
		_, _ = runCLI(10*time.Second, "config", "set-protocol", proto)
	}
	if envOr("ADGUARD_TUN_ROUTING_MODE", "AUTO") != "" {
		rm := strings.ToUpper(envOr("ADGUARD_TUN_ROUTING_MODE", "AUTO"))
		if rm == "AUTO" || rm == "SCRIPT" || rm == "NONE" {
			_, _ = runCLI(10*time.Second, "config", "set-tun-routing-mode", rm)
		}
	}
}

func checkProxyTrace() map[string]any {
	socksUser := strings.TrimSpace(os.Getenv("ADGUARD_SOCKS_USER"))
	socksPass := strings.TrimSpace(os.Getenv("ADGUARD_SOCKS_PASS"))
	mode := strings.ToUpper(envOr("ADGUARD_MODE", "SOCKS"))

	args := []string{"-fsS", "--max-time", "6"}
	if mode == "SOCKS" {
		proxyURL := "socks5h://127.0.0.1:" + socksBackendPort
		args = append(args, "-x", proxyURL)
		if !relayEnabled && socksUser != "" && socksPass != "" {
			args = append(args, "--proxy-user", socksUser+":"+socksPass)
		}
	}
	args = append(args, "https://cloudflare.com/cdn-cgi/trace")

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "curl", args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	lat := time.Since(start).Milliseconds()

	out := map[string]any{
		"ok":         false,
		"latency_ms": lat,
	}
	if err != nil {
		out["error"] = strings.TrimSpace(buf.String())
		return out
	}
	raw := map[string]string{}
	sc := bufio.NewScanner(&buf)
	for sc.Scan() {
		if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok {
			raw[k] = v
		}
	}
	out["ok"] = true
	out["ip"] = raw["ip"]
	out["loc"] = raw["loc"]
	out["colo"] = raw["colo"]
	return out
}

func startLogin() error {
	login.mu.Lock()
	defer login.mu.Unlock()
	if login.running {
		return nil
	}
	cmd := exec.Command("script", "-qefc", cliBinPath+" login", "/dev/null")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	login.running = true
	login.url = ""
	login.code = ""
	login.errMsg = ""
	login.output = nil
	login.cmd = cmd
	login.stdin = stdin
	addLog("Started AdGuard VPN device-code login session")

	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := strings.TrimSpace(stripANSI(sc.Text()))
			if line == "" {
				continue
			}
			addLog("login: " + line)
			login.mu.Lock()
			login.output = append(login.output, line)
			if len(login.output) > 40 {
				login.output = login.output[len(login.output)-40:]
			}
			if m := urlRe.FindString(line); m != "" {
				login.url = strings.TrimRight(m, ".,)")
				if u, e := url.Parse(login.url); e == nil {
					if c := u.Query().Get("user_code"); c != "" {
						login.code = c
					}
				}
			}
			if login.code == "" {
				if cm := codeRe.FindStringSubmatch(line); len(cm) > 1 {
					login.code = cm[1]
				}
			}
			login.mu.Unlock()
		}
		err := cmd.Wait()
		login.mu.Lock()
		login.running = false
		login.stdin = nil
		login.cmd = nil
		if err != nil {
			login.errMsg = err.Error()
		}
		login.mu.Unlock()
		addLog("Login session ended")
	}()
	return nil
}

func sendLoginInput(s string) bool {
	login.mu.Lock()
	defer login.mu.Unlock()
	if !login.running || login.stdin == nil {
		return false
	}
	_, err := io.WriteString(login.stdin, s)
	return err == nil
}

func cancelLogin() {
	login.mu.Lock()
	stdin := login.stdin
	cmd := login.cmd
	login.mu.Unlock()
	if stdin != nil {
		_, _ = io.WriteString(stdin, "x\n")
	}
	if cmd != nil && cmd.Process != nil {
		time.AfterFunc(400*time.Millisecond, func() {
			_ = cmd.Process.Kill()
		})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func maybeAutoConnect() {
	ac := strings.ToLower(envOr("ADGUARD_AUTO_CONNECT", "true"))
	if ac != "true" && ac != "1" && ac != "yes" {
		return
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		statusOut, _ := runCLI(10*time.Second, "status")
		lower := strings.ToLower(statusOut)
		if strings.Contains(lower, "not logged in") || strings.Contains(lower, "log in") {
			addLog("auto-connect skipped: not logged in yet")
			return
		}
		if strings.Contains(lower, "connected") && !strings.Contains(lower, "disconnected") && !strings.Contains(lower, "not connected") {
			addLog("auto-connect: already connected")
			return
		}
		loc := strings.TrimSpace(os.Getenv("ADGUARD_LOCATION"))
		var args []string
		if loc != "" && safeLocRe.MatchString(loc) {
			args = []string{"connect", "-l", loc, "-y"}
		} else {
			args = []string{"connect", "-f", "-y"}
		}
		addLog("auto-connect: running adguardvpn-cli " + strings.Join(args, " "))
		out, err := runCLI(35*time.Second, args...)
		if err != nil {
			addLog("auto-connect failed: " + out + " " + err.Error())
		} else {
			addLog("auto-connect: " + out)
		}
	}()
}

func main() {
	port := envOr("PORT", "7702")
	applyStartupConfig()
	maybeAutoConnect()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": appVersion})
	})

	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		statusOut, statusErr := runCLI(10*time.Second, "status")
		cfgOut, _ := runCLI(10*time.Second, "config", "show")
		licOut, _ := runCLI(10*time.Second, "license")
		verOut, _ := runCLI(5*time.Second, "--version")

		connected := strings.Contains(strings.ToLower(statusOut), "connected") &&
			!strings.Contains(strings.ToLower(statusOut), "disconnected") &&
			!strings.Contains(strings.ToLower(statusOut), "not connected")

		loggedOut := strings.Contains(strings.ToLower(statusOut), "not logged in") ||
			strings.Contains(strings.ToLower(statusOut), "log in") ||
			strings.Contains(strings.ToLower(licOut), "not logged in")

		var trace map[string]any
		if r.URL.Query().Get("trace") == "1" {
			trace = checkProxyTrace()
		}

		login.mu.Lock()
		ls := map[string]any{
			"running": login.running,
			"url":     login.url,
			"code":    login.code,
			"output":  login.output,
			"error":   login.errMsg,
		}
		login.mu.Unlock()

		socksUser := strings.TrimSpace(os.Getenv("ADGUARD_SOCKS_USER"))
		socksPass := strings.TrimSpace(os.Getenv("ADGUARD_SOCKS_PASS"))
		authEnabled := socksUser != "" && socksPass != ""

		writeJSON(w, http.StatusOK, map[string]any{
			"version":      verOut,
			"ui_version":   appVersion,
			"connected":    connected,
			"logged_out":   loggedOut,
			"status_text":  statusOut,
			"status_error": errString(statusErr),
			"config_text":  cfgOut,
			"license_text": licOut,
			"mode":         strings.ToUpper(envOr("ADGUARD_MODE", "SOCKS")),
			"socks_port":   envOr("ADGUARD_SOCKS_PORT", "1081"),
			"socks_auth":   authEnabled,
			"socks_relay":  relayEnabled,
			"socks_user":   socksUser,
			"login":        ls,
			"trace":        trace,
			"logs":         getLogs(),
		})
	})

	mux.HandleFunc("GET /api/locations", func(w http.ResponseWriter, r *http.Request) {
		out, err := runCLI(15*time.Second, "list-locations")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": out + " " + err.Error()})
			return
		}
		var rows []string
		for _, line := range strings.Split(out, "\n") {
			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(strings.ToUpper(t), "ISO") || strings.HasPrefix(t, "---") || strings.HasPrefix(strings.ToLower(t), "ping") {
				continue
			}
			rows = append(rows, t)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "raw": out, "rows": rows})
	})

	mux.HandleFunc("POST /api/login/start", func(w http.ResponseWriter, r *http.Request) {
		if err := startLogin(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/login/check", func(w http.ResponseWriter, r *http.Request) {
		ok := sendLoginInput("s\n")
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok})
	})

	mux.HandleFunc("POST /api/login/cancel", func(w http.ResponseWriter, r *http.Request) {
		cancelLogin()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		out, err := runCLI(15*time.Second, "logout")
		addLog("logout: " + out)
		writeJSON(w, http.StatusOK, map[string]any{"ok": err == nil, "output": out})
	})

	mux.HandleFunc("POST /api/connect", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Location string `json:"location"`
			Fastest  bool   `json:"fastest"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		loc := strings.TrimSpace(body.Location)
		var args []string
		if body.Fastest || loc == "" {
			args = []string{"connect", "-f", "-y"}
		} else {
			if !safeLocRe.MatchString(loc) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid location"})
				return
			}
			args = []string{"connect", "-l", loc, "-y"}
		}
		addLog("Running: adguardvpn-cli " + strings.Join(args, " "))
		out, err := runCLI(35*time.Second, args...)
		addLog("connect: " + out)
		writeJSON(w, http.StatusOK, map[string]any{"ok": err == nil, "output": out, "error": errString(err)})
	})

	mux.HandleFunc("POST /api/disconnect", func(w http.ResponseWriter, r *http.Request) {
		out, err := runCLI(15*time.Second, "disconnect")
		addLog("disconnect: " + out)
		writeJSON(w, http.StatusOK, map[string]any{"ok": err == nil, "output": out, "error": errString(err)})
	})

	mux.HandleFunc("POST /api/config", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Protocol    string `json:"protocol"`
			Mode        string `json:"mode"`
			PostQuantum string `json:"post_quantum"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		var msgs []string
		if p := strings.ToLower(strings.TrimSpace(body.Protocol)); p == "auto" || p == "http2" || p == "quic" {
			out, _ := runCLI(10*time.Second, "config", "set-protocol", p)
			msgs = append(msgs, "protocol="+p+" "+out)
		}
		if m := strings.ToUpper(strings.TrimSpace(body.Mode)); m == "SOCKS" || m == "TUN" {
			out, _ := runCLI(10*time.Second, "config", "set-mode", m)
			_ = os.Setenv("ADGUARD_MODE", m)
			msgs = append(msgs, "mode="+m+" "+out)
		}
		if pq := strings.ToLower(strings.TrimSpace(body.PostQuantum)); pq == "on" || pq == "off" {
			out, _ := runCLI(10*time.Second, "config", "set-post-quantum", pq)
			msgs = append(msgs, "post-quantum="+pq+" "+out)
		}
		summary := strings.Join(msgs, " | ")
		addLog("config: " + summary)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": summary})
	})

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, indexHTML)
	})

	log.Printf("adguard-vpn-ui %s listening on :%s", appVersion, port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>AdGuard VPN Control</title>
<style>
  :root { color-scheme: dark; --bg:#0a1014; --card:#101920; --border:#1f2f3b; --text:#ecf2f6; --muted:#8fa5b5; --accent:#22c55e; --warn:#f59e0b; --err:#ef4444; }
  * { box-sizing:border-box; }
  body { margin:0; font-family:ui-sans-serif,system-ui,-apple-system,sans-serif; background:var(--bg); color:var(--text); padding:24px; }
  .wrap { max-width:860px; margin:0 auto; display:flex; flex-direction:column; gap:16px; }
  .header { display:flex; align-items:center; justify-content:space-between; gap:12px; flex-wrap:wrap; }
  .title { display:flex; align-items:center; gap:12px; }
  .logo { width:42px; height:42px; border-radius:12px; background:linear-gradient(135deg,#22c55e,#16a34a); display:grid; place-items:center; font-weight:800; color:#052e16; font-size:18px; }
  h1 { margin:0; font-size:20px; }
  .sub { margin:2px 0 0; font-size:12.5px; color:var(--muted); }
  .pill { padding:6px 12px; border-radius:999px; font-size:12px; font-weight:700; text-transform:uppercase; border:1px solid var(--border); background:var(--card); }
  .pill.on { color:#86efac; border-color:rgba(34,197,94,.45); background:rgba(34,197,94,.12); }
  .pill.off { color:#fca5a5; border-color:rgba(239,68,68,.45); background:rgba(239,68,68,.12); }
  .pill.wait { color:#fcd34d; border-color:rgba(245,158,11,.45); background:rgba(245,158,11,.12); }
  .card { background:var(--card); border:1px solid var(--border); border-radius:16px; padding:16px 18px; display:flex; flex-direction:column; gap:10px; }
  .label { font-size:11px; text-transform:uppercase; letter-spacing:.05em; color:var(--muted); font-weight:600; }
  .row { display:flex; gap:8px; flex-wrap:wrap; align-items:center; }
  button, select, input { background:#16222c; color:var(--text); border:1px solid var(--border); border-radius:9px; padding:8px 12px; font-size:13px; }
  button { cursor:pointer; font-weight:600; }
  button:hover { background:#20313f; }
  button.primary { background:var(--accent); color:#052e16; border-color:var(--accent); }
  button.danger { background:rgba(239,68,68,.15); color:#fca5a5; border-color:rgba(239,68,68,.4); }
  input, select { min-width:160px; }
  pre { margin:0; background:#0b1217; border:1px solid var(--border); border-radius:10px; padding:10px 12px; font-size:12px; overflow:auto; max-height:180px; white-space:pre-wrap; word-break:break-word; color:#cbd5e1; }
  a.authlink { color:#86efac; word-break:break-all; font-family:ui-monospace,monospace; font-size:13px; }
  .endpoint { display:flex; justify-content:space-between; align-items:center; gap:10px; background:#0b1217; border:1px solid var(--border); border-radius:10px; padding:10px 12px; }
  .endpoint code { font-size:13px; overflow-x:auto; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(170px,1fr)); gap:10px; }
  .metric { background:#0b1217; border:1px solid var(--border); border-radius:10px; padding:10px 12px; }
  .val { font-size:14px; font-weight:600; font-family:ui-monospace,monospace; margin-top:3px; }
  .muted { font-size:12.5px; color:var(--muted); margin:0; }
</style>
</head>
<body>
<div class="wrap">
  <div class="header">
    <div class="title">
      <div class="logo">A</div>
      <div>
        <h1>AdGuard VPN</h1>
        <p class="sub" id="verLine">CLI control panel &amp; SOCKS5/TUN gateway</p>
      </div>
    </div>
    <div class="row">
      <span id="statusPill" class="pill wait">Loading…</span>
      <button onclick="refresh(true)">Check Exit IP</button>
      <button onclick="refresh(false)">Refresh</button>
    </div>
  </div>

  <div class="card">
    <div class="label">Account &amp; Authentication</div>
    <div class="row">
      <button class="primary" onclick="post('/api/login/start')">Start Device Login</button>
      <button id="btnSpeedCheck" style="display:none" onclick="post('/api/login/check')">Speed Up Check</button>
      <button id="btnCancelLogin" class="danger" style="display:none" onclick="post('/api/login/cancel')">Cancel Login</button>
      <button class="danger" onclick="if(confirm('Log out of AdGuard VPN?')) post('/api/logout')">Logout</button>
    </div>
    <div id="loginBox" style="display:none;background:#0b1217;border:1px solid rgba(34,197,94,.4);border-radius:10px;padding:12px;">
      <div class="label">Open this link to sign in</div>
      <div style="margin:6px 0;"><a id="loginLink" class="authlink" target="_blank" rel="noopener"></a></div>
      <div class="muted" id="loginCode"></div>
    </div>
    <pre id="licText">—</pre>
  </div>

  <div class="card">
    <div class="label">Connection</div>
    <div class="row">
      <button class="primary" onclick="connectFastest()">Connect Fastest</button>
      <input id="locInput" placeholder="Location (e.g. DE, Amsterdam, US)">
      <button onclick="connectSelected()">Connect Location</button>
      <button class="danger" onclick="post('/api/disconnect')">Disconnect</button>
      <button onclick="loadLocations()">Load Locations</button>
    </div>
    <div class="grid">
      <div class="metric"><div class="label">Mode / Port</div><div class="val" id="modeVal">—</div></div>
      <div class="metric"><div class="label">Exit IP</div><div class="val" id="exitIp">—</div></div>
      <div class="metric"><div class="label">Exit Country</div><div class="val" id="exitLoc">—</div></div>
      <div class="metric"><div class="label">Latency</div><div class="val" id="exitLat">—</div></div>
    </div>
    <pre id="statusText">—</pre>
    <pre id="locList" style="display:none;"></pre>
  </div>

  <div class="card">
    <div class="label">Proxy Endpoint &amp; Settings</div>
    <div class="endpoint">
      <div><div class="label">SOCKS5 URL</div><code id="socksUrl"></code></div>
      <button onclick="copyUrl()">Copy</button>
    </div>
    <p class="muted" id="authNote"></p>
    <div class="row">
      <select id="modeSel"><option value="SOCKS">Mode: SOCKS5</option><option value="TUN">Mode: TUN</option></select>
      <select id="protoSel"><option value="auto">Protocol: auto</option><option value="http2">Protocol: http2</option><option value="quic">Protocol: quic</option></select>
      <select id="pqSel"><option value="">Post-Quantum: keep</option><option value="on">Post-Quantum: on</option><option value="off">Post-Quantum: off</option></select>
      <button onclick="saveConfig()">Apply Config</button>
    </div>
    <pre id="cfgText">—</pre>
  </div>

  <div class="card">
    <div class="label">Recent Logs</div>
    <pre id="logsBox">—</pre>
  </div>
</div>
<script>
const host = location.hostname || '127.0.0.1';
async function post(path, body) {
  const res = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body ? JSON.stringify(body) : '{}'
  });
  await refresh(false);
  return res.json();
}
function connectFastest() { post('/api/connect', { fastest: true }); }
function connectSelected() {
  const v = document.getElementById('locInput').value.trim();
  post('/api/connect', { location: v, fastest: !v });
}
function saveConfig() {
  post('/api/config', {
    mode: document.getElementById('modeSel').value,
    protocol: document.getElementById('protoSel').value,
    post_quantum: document.getElementById('pqSel').value
  });
}
function copyUrl() {
  navigator.clipboard.writeText(document.getElementById('socksUrl').textContent);
}
async function loadLocations() {
  const box = document.getElementById('locList');
  box.style.display = 'block';
  box.textContent = 'Loading locations…';
  const d = await (await fetch('/api/locations')).json();
  box.textContent = d.ok ? d.raw : (d.error || 'Failed to load locations');
}
async function refresh(withTrace) {
  const d = await (await fetch('/api/status' + (withTrace ? '?trace=1' : ''))).json();
  const pill = document.getElementById('statusPill');
  if (d.connected) { pill.className = 'pill on'; pill.textContent = 'CONNECTED'; }
  else if (d.logged_out) { pill.className = 'pill wait'; pill.textContent = 'LOGIN REQUIRED'; }
  else { pill.className = 'pill off'; pill.textContent = 'DISCONNECTED'; }

  document.getElementById('verLine').textContent = (d.version || 'adguardvpn-cli') + ' • UI v' + d.ui_version;
  document.getElementById('statusText').textContent = d.status_text || d.status_error || '—';
  document.getElementById('licText').textContent = d.license_text || '—';
  document.getElementById('cfgText').textContent = d.config_text || '—';
  document.getElementById('logsBox').textContent = (d.logs || []).join('\n') || '—';
  document.getElementById('modeVal').textContent = d.mode + ' :' + d.socks_port;
  document.getElementById('modeSel').value = d.mode;

  const userPart = d.socks_auth ? (encodeURIComponent(d.socks_user) + ':<password>@') : '';
  document.getElementById('socksUrl').textContent = 'socks5://' + userPart + host + ':' + d.socks_port;
  document.getElementById('authNote').textContent = d.socks_auth
    ? 'Authenticated LAN SOCKS5 enabled on 0.0.0.0:' + d.socks_port + '. Replace <password> with ADGUARD_SOCKS_PASS.'
    : 'Automatically exposed on 0.0.0.0:' + d.socks_port + ' (no password, LAN/Docker mode via built-in relay). Set ADGUARD_SOCKS_USER and ADGUARD_SOCKS_PASS in App Settings if you want auth.';

  if (d.trace) {
    document.getElementById('exitIp').textContent = d.trace.ok ? (d.trace.ip || '—') : 'ERR';
    document.getElementById('exitLoc').textContent = d.trace.ok ? (d.trace.loc || '—') : '—';
    document.getElementById('exitLat').textContent = d.trace.latency_ms ? d.trace.latency_ms + ' ms' : '—';
  }

  const l = d.login || {};
  document.getElementById('btnSpeedCheck').style.display = l.running ? '' : 'none';
  document.getElementById('btnCancelLogin').style.display = l.running ? '' : 'none';
  const box = document.getElementById('loginBox');
  if (l.running && l.url) {
    box.style.display = 'block';
    const a = document.getElementById('loginLink');
    a.href = l.url;
    a.textContent = l.url;
    document.getElementById('loginCode').textContent = l.code ? ('Device code: ' + l.code) : 'Complete sign-in in your browser, then click Speed Up Check.';
  } else {
    box.style.display = 'none';
  }
}
refresh(false);
setInterval(() => refresh(false), 5000);
</script>
</body>
</html>
`
