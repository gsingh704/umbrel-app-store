package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const appVersion = "0.1.0"

var (
	ansiRe    = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	urlRe     = regexp.MustCompile(`https://[^\s"'<>]+`)
	codeRe    = regexp.MustCompile(`(?:user_code=|code[:\s]+)([A-Za-z0-9-]{4,})`)
	safeLocRe = regexp.MustCompile(`^[a-zA-Z0-9 .,'()_-]{1,64}$`)
)

type Status struct {
	Mode        string `json:"mode"`
	Provider    string `json:"provider"`
	KillSwitch  bool   `json:"kill_switch"`
	OK          bool   `json:"ok"`
	ExitIP      string `json:"exit_ip,omitempty"`
	Loc         string `json:"loc,omitempty"`
	Colo        string `json:"colo,omitempty"`
	Warp        string `json:"warp,omitempty"`
	TunnelIf    string `json:"tunnel_if,omitempty"`
	LatencyMs   int64  `json:"latency_ms"`
	Error       string `json:"error,omitempty"`
	CheckedAt   string `json:"checked_at"`
	LoginNeeded bool   `json:"login_needed"`
	StatusText  string `json:"status_text,omitempty"`
}

type loginState struct {
	mu      sync.Mutex
	running bool
	url     string
	code    string
	output  []string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
}

var (
	mode      string
	provider  string
	ksActive  bool
	login     = &loginState{}
	logsMu    sync.Mutex
	appLogs   []string
	statusMu  sync.RWMutex
	curStatus Status
)

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

func addLog(line string) {
	line = strings.TrimSpace(stripANSI(line))
	if line == "" {
		return
	}
	log.Println(line)
	logsMu.Lock()
	defer logsMu.Unlock()
	appLogs = append(appLogs, fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line))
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

func runCmd(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return strings.TrimSpace(stripANSI(buf.String())), err
}

func installKillSwitch() {
	// Block UID 1000 (rivulet-engine) from sending ANY non-LAN packet out eth0 (IPv4 & IPv6).
	// Root (warp-svc / adguardvpn-cli) is unaffected so VPN daemons can always connect/reconnect.
	rules := [][]string{
		{"iptables", "-C", "OUTPUT", "-o", "eth0", "-m", "owner", "--uid-owner", "1000", "-j", "REJECT"},
		{"iptables", "-I", "OUTPUT", "1", "-o", "eth0", "-m", "owner", "--uid-owner", "1000", "-j", "REJECT"},
		{"iptables", "-I", "OUTPUT", "1", "-o", "eth0", "-d", "192.168.0.0/16", "-m", "owner", "--uid-owner", "1000", "-j", "ACCEPT"},
		{"iptables", "-I", "OUTPUT", "1", "-o", "eth0", "-d", "172.16.0.0/12", "-m", "owner", "--uid-owner", "1000", "-j", "ACCEPT"},
		{"iptables", "-I", "OUTPUT", "1", "-o", "eth0", "-d", "10.0.0.0/8", "-m", "owner", "--uid-owner", "1000", "-j", "ACCEPT"},
	}
	if _, err := runCmd(5*time.Second, rules[0][0], rules[0][1:]...); err != nil {
		for _, r := range rules[1:] {
			if out, e := runCmd(5*time.Second, r[0], r[1:]...); e != nil {
				addLog("iptables error: " + strings.Join(r, " ") + " -> " + out)
			}
		}
	}
	// IPv6 block for UID 1000 on eth0 (ignore if ip6tables unavailable)
	if _, err := runCmd(5*time.Second, "ip6tables", "-C", "OUTPUT", "-o", "eth0", "-m", "owner", "--uid-owner", "1000", "-j", "REJECT"); err != nil {
		_, _ = runCmd(5*time.Second, "ip6tables", "-I", "OUTPUT", "1", "-o", "eth0", "-m", "owner", "--uid-owner", "1000", "-j", "REJECT")
	}
	ksActive = true
	addLog("Kill switch active: UID 1000 (rivulet-engine) blocked from public egress on eth0 (IPv4+IPv6)")
}

func startWarp() {
	_ = os.MkdirAll("/run/dbus", 0o755)
	_ = os.Remove("/run/dbus/pid")
	_, _ = runCmd(5*time.Second, "dbus-daemon", "--config-file=/usr/share/dbus-1/system.conf")

	cmd := exec.Command("warp-svc", "--accept-tos")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		addLog("failed to start warp-svc: " + err.Error())
		return
	}
	addLog("Started warp-svc; waiting for daemon...")
	time.Sleep(3 * time.Second)

	if _, err := os.Stat("/data/warp/reg.json"); os.IsNotExist(err) {
		out, err := runCmd(25*time.Second, "warp-cli", "--accept-tos", "registration", "new")
		addLog("warp registration: " + out + errSuffix(err))
		if key := strings.TrimSpace(os.Getenv("WARP_LICENSE_KEY")); key != "" {
			lo, le := runCmd(20*time.Second, "warp-cli", "--accept-tos", "registration", "license", key)
			addLog("warp license: " + lo + errSuffix(le))
		}
	}
	out, err := runCmd(15*time.Second, "warp-cli", "--accept-tos", "mode", "warp")
	addLog("warp mode warp: " + out + errSuffix(err))
	out, err = runCmd(20*time.Second, "warp-cli", "--accept-tos", "connect")
	addLog("warp connect: " + out + errSuffix(err))
}

func startAdGuard() {
	_, _ = runCmd(10*time.Second, "adguardvpn-cli", "config", "set-show-hints", "off")
	_, _ = runCmd(10*time.Second, "adguardvpn-cli", "config", "set-show-notifications", "off")
	_, _ = runCmd(10*time.Second, "adguardvpn-cli", "config", "set-mode", "TUN")
	_, _ = runCmd(10*time.Second, "adguardvpn-cli", "config", "set-tun-routing-mode", "AUTO")
	_, _ = runCmd(10*time.Second, "adguardvpn-cli", "config", "set-change-system-dns", "off")
	if proto := strings.ToLower(envOr("ADGUARD_PROTOCOL", "auto")); proto == "auto" || proto == "http2" || proto == "quic" {
		_, _ = runCmd(10*time.Second, "adguardvpn-cli", "config", "set-protocol", proto)
	}
	st, _ := runCmd(10*time.Second, "adguardvpn-cli", "status")
	lower := strings.ToLower(st)
	if strings.Contains(lower, "not logged in") || strings.Contains(lower, "log in") {
		addLog("AdGuard VPN TUN waiting for one-time device login (open /vpn/)")
		return
	}
	loc := strings.TrimSpace(os.Getenv("ADGUARD_LOCATION"))
	var args []string
	if loc != "" && safeLocRe.MatchString(loc) {
		args = []string{"connect", "-l", loc, "-y"}
	} else {
		args = []string{"connect", "-f", "-y"}
	}
	out, err := runCmd(35*time.Second, "adguardvpn-cli", args...)
	addLog("adguard connect: " + out + errSuffix(err))
}

func detectTunIf() string {
	out, err := runCmd(4*time.Second, "ip", "-o", "link", "show")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		parts := strings.Split(line, ":")
		if len(parts) < 2 {
			continue
		}
		name := strings.TrimSpace(parts[1])
		if strings.HasPrefix(name, "CloudflareWARP") || strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "agv") {
			return name
		}
	}
	return ""
}

func probe() Status {
	st := Status{
		Mode:       mode,
		Provider:   provider,
		KillSwitch: ksActive,
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if mode != "tunnel" {
		st.OK = true
		st.StatusText = "Tunnel inactive (mode=" + mode + ")"
		return st
	}
	st.TunnelIf = detectTunIf()
	if provider == "adguard-vpn" {
		txt, _ := runCmd(8*time.Second, "adguardvpn-cli", "status")
		st.StatusText = txt
		low := strings.ToLower(txt)
		if strings.Contains(low, "not logged in") || strings.Contains(low, "log in") {
			st.LoginNeeded = true
			st.Error = "AdGuard VPN login required — open /vpn/ to sign in once"
			return st
		}
	} else if provider == "warp" {
		txt, _ := runCmd(8*time.Second, "warp-cli", "--accept-tos", "status")
		st.StatusText = txt
	}

	// Probe as UID 1000 (exact same user & iptables kill-switch path as rivulet-engine!)
	start := time.Now()
	out, err := runCmd(8*time.Second, "su", "-s", "/bin/sh", "rivulet", "-c", "curl -fsS --max-time 6 https://cloudflare.com/cdn-cgi/trace")
	st.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		st.OK = false
		if out != "" {
			st.Error = out
		} else {
			st.Error = err.Error()
		}
		return st
	}
	raw := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok {
			raw[k] = v
		}
	}
	st.ExitIP = raw["ip"]
	st.Loc = raw["loc"]
	st.Colo = raw["colo"]
	st.Warp = raw["warp"]
	if provider == "warp" && raw["warp"] != "on" && raw["warp"] != "plus" {
		st.OK = false
		st.Error = "Traffic did not exit via Cloudflare WARP (warp=" + raw["warp"] + ")"
		return st
	}
	if st.ExitIP == "" {
		st.OK = false
		st.Error = "Empty trace response"
		return st
	}
	st.OK = true
	return st
}

func refreshStatus() Status {
	st := probe()
	statusMu.Lock()
	prev := curStatus
	curStatus = st
	statusMu.Unlock()
	if prev.CheckedAt == "" || prev.OK != st.OK {
		addLog(fmt.Sprintf("tunnel [%s] ok=%v if=%s ip=%s err=%s", st.Provider, st.OK, st.TunnelIf, st.ExitIP, st.Error))
	}
	return st
}

func startAdGuardLogin() error {
	login.mu.Lock()
	defer login.mu.Unlock()
	if login.running {
		return nil
	}
	cmd := exec.Command("script", "-qefc", "adguardvpn-cli login", "/dev/null")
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
	login.output = nil
	login.cmd = cmd
	login.stdin = stdin
	addLog("Started AdGuard VPN login session")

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
		_ = cmd.Wait()
		login.mu.Lock()
		login.running = false
		login.stdin = nil
		login.cmd = nil
		login.mu.Unlock()
		addLog("AdGuard login finished; attempting TUN connect")
		if mode == "tunnel" && provider == "adguard-vpn" {
			go startAdGuard()
		}
	}()
	return nil
}

func errSuffix(err error) string {
	if err == nil {
		return ""
	}
	return " (" + err.Error() + ")"
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	mode = strings.ToLower(envOr("RIVULET_VPN_MODE", "tunnel"))
	provider = strings.ToLower(envOr("RIVULET_VPN_PROVIDER", "warp"))
	if provider == "adguard" {
		provider = "adguard-vpn"
	} else if provider == "cloudflare-warp" {
		provider = "warp"
	}
	port := envOr("PORT", "7703")

	if mode == "tunnel" {
		if provider == "warp" || provider == "adguard-vpn" {
			installKillSwitch()
			go func() {
				if provider == "warp" {
					startWarp()
				} else {
					startAdGuard()
				}
				refreshStatus()
			}()
		} else {
			addLog("tunnel mode selected with provider=" + provider + "; installing kill switch")
			installKillSwitch()
		}
	} else {
		addLog("VPN tunnel sidecar idle (mode=" + mode + ", provider=" + provider + ")")
	}

	go func() {
		time.Sleep(1500 * time.Millisecond)
		refreshStatus()
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for range t.C {
			refreshStatus()
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": appVersion})
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		var st Status
		if r.URL.Query().Get("refresh") == "1" {
			st = refreshStatus()
		} else {
			statusMu.RLock()
			st = curStatus
			statusMu.RUnlock()
		}
		writeJSON(w, 200, st)
	})
	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		statusMu.RLock()
		st := curStatus
		statusMu.RUnlock()
		login.mu.Lock()
		ls := map[string]any{"running": login.running, "url": login.url, "code": login.code}
		login.mu.Unlock()
		writeJSON(w, 200, map[string]any{"status": st, "login": ls, "logs": getLogs()})
	})
	mux.HandleFunc("POST /api/login/start", func(w http.ResponseWriter, r *http.Request) {
		if provider != "adguard-vpn" {
			writeJSON(w, 400, map[string]any{"ok": false, "error": "Login is only needed for adguard-vpn"})
			return
		}
		if err := startAdGuardLogin(); err != nil {
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/reconnect", func(w http.ResponseWriter, r *http.Request) {
		go func() {
			if provider == "warp" {
				out, err := runCmd(20*time.Second, "warp-cli", "--accept-tos", "connect")
				addLog("warp reconnect: " + out + errSuffix(err))
			} else if provider == "adguard-vpn" {
				startAdGuard()
			}
			refreshStatus()
		}()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, uiHTML)
	})

	log.Printf("rivulet-vpn-tunnel %s listening on :%s (mode=%s provider=%s)", appVersion, port, mode, provider)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

const uiHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Rivulet VPN Tunnel</title>
<style>
  :root{color-scheme:dark;--bg:#0b0e14;--card:#131823;--border:#232b3d;--text:#eef2f7;--muted:#94a3b8;--ok:#22c55e;--err:#ef4444;--warn:#f59e0b}
  *{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font-family:ui-sans-serif,system-ui,-apple-system,sans-serif;padding:24px}
  .wrap{max-width:740px;margin:0 auto;display:flex;flex-direction:column;gap:14px}
  .card{background:var(--card);border:1px solid var(--border);border-radius:16px;padding:16px 18px}
  .hdr{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap}
  .pill{padding:5px 12px;border-radius:999px;font-size:12px;font-weight:700;text-transform:uppercase;border:1px solid var(--border)}
  .pill.on{color:#86efac;border-color:rgba(34,197,94,.45);background:rgba(34,197,94,.12)}
  .pill.off{color:#fca5a5;border-color:rgba(239,68,68,.45);background:rgba(239,68,68,.12)}
  .grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px;margin-top:10px}
  .m{background:#0b1018;border:1px solid var(--border);border-radius:10px;padding:10px 12px}
  .lbl{font-size:11px;text-transform:uppercase;color:var(--muted);letter-spacing:.05em}
  .val{font-size:14px;font-weight:600;font-family:ui-monospace,monospace;margin-top:3px;word-break:break-all}
  button{background:#1e293b;color:var(--text);border:1px solid var(--border);border-radius:8px;padding:8px 13px;font-weight:600;cursor:pointer}
  button.primary{background:#38bdf8;color:#082f49;border-color:#38bdf8}
  pre{background:#0b1018;border:1px solid var(--border);border-radius:10px;padding:10px;font-size:12px;max-height:220px;overflow:auto;margin:8px 0 0;white-space:pre-wrap;color:#cbd5e1}
  a{color:#86efac;word-break:break-all}
</style></head><body>
<div class="wrap">
  <div class="hdr">
    <div><h1 style="margin:0;font-size:20px">Rivulet VPN Tunnel</h1><div style="font-size:12.5px;color:var(--muted)">Full-tunnel P2P protection with UID 1000 iptables kill switch</div></div>
    <span id="pill" class="pill off">Checking…</span>
  </div>
  <div class="card">
    <div style="display:flex;gap:8px;flex-wrap:wrap">
      <button class="primary" onclick="location.href='../'">Open Stremio Web</button>
      <button onclick="fetch('api/reconnect',{method:'POST'}).then(load)">Reconnect</button>
      <button id="loginBtn" style="display:none" onclick="fetch('api/login/start',{method:'POST'}).then(load)">Login AdGuard VPN</button>
      <button onclick="load()">Refresh</button>
    </div>
    <div id="loginBox" style="display:none;margin-top:12px;padding:12px;border-radius:10px;background:#0b1018;border:1px solid rgba(34,197,94,.4)">
      <div class="lbl">Open to authorize AdGuard VPN</div>
      <div style="margin:6px 0"><a id="loginLink" target="_blank" rel="noopener"></a></div>
      <div id="loginCode" style="font-size:12.5px;color:var(--muted)"></div>
    </div>
    <div class="grid">
      <div class="m"><div class="lbl">Mode / Provider</div><div class="val" id="mp">—</div></div>
      <div class="m"><div class="lbl">Kill Switch</div><div class="val" id="ks">—</div></div>
      <div class="m"><div class="lbl">Exit IP (UID 1000)</div><div class="val" id="ip">—</div></div>
      <div class="m"><div class="lbl">Tunnel Interface</div><div class="val" id="tif">—</div></div>
    </div>
    <pre id="err" style="display:none;color:#fca5a5"></pre>
  </div>
  <div class="card">
    <div class="lbl">Tunnel Logs</div>
    <pre id="logs">—</pre>
  </div>
</div>
<script>
async function load(){
  const d = await (await fetch('api/info')).json();
  const s = d.status || {};
  const pill = document.getElementById('pill');
  pill.className = 'pill ' + (s.ok ? 'on' : 'off');
  pill.textContent = s.ok ? 'TUNNEL OK' : 'BLOCKED';
  document.getElementById('mp').textContent = (s.mode||'—') + ' / ' + (s.provider||'—');
  document.getElementById('ks').textContent = s.kill_switch ? 'ACTIVE' : 'OFF';
  document.getElementById('ip').textContent = s.exit_ip ? (s.exit_ip + (s.loc?' ('+s.loc+')':'')) : '—';
  document.getElementById('tif').textContent = s.tunnel_if || '—';
  document.getElementById('loginBtn').style.display = s.provider === 'adguard-vpn' ? '' : 'none';
  const err = document.getElementById('err');
  if(s.error){ err.style.display='block'; err.textContent = s.error; } else { err.style.display='none'; }
  const l = d.login || {};
  const lb = document.getElementById('loginBox');
  if(l.running && l.url){
    lb.style.display='block';
    const a = document.getElementById('loginLink'); a.href=l.url; a.textContent=l.url;
    document.getElementById('loginCode').textContent = l.code ? 'Code: '+l.code : '';
  } else { lb.style.display='none'; }
  document.getElementById('logs').textContent = (d.logs||[]).join('\n') || '—';
}
load(); setInterval(load, 4000);
</script></body></html>`
