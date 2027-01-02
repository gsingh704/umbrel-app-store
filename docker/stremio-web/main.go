package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const appVersion = "0.3.0"

type vpnStatus struct {
	Mode       string `json:"mode"`
	Provider   string `json:"provider"`
	ProxyURL   string `json:"proxy_url,omitempty"`
	TunnelIf   string `json:"tunnel_if,omitempty"`
	KillSwitch bool   `json:"kill_switch"`
	Required   bool   `json:"required"`
	OK         bool   `json:"ok"`
	ExitIP     string `json:"exit_ip,omitempty"`
	Loc        string `json:"loc,omitempty"`
	Colo       string `json:"colo,omitempty"`
	LatencyMs  int64  `json:"latency_ms"`
	Error      string `json:"error,omitempty"`
	CheckedAt  string `json:"checked_at"`
}

type vpnGate struct {
	mode       string
	provider   string
	proxyURL   string
	sidecarURL string
	required   bool
	mu         sync.RWMutex
	status     vpnStatus
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func parseBool(s string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func resolveProvider() (provider, proxyURL string) {
	provider = strings.ToLower(envOr("RIVULET_VPN_PROVIDER", "adguard-vpn"))
	switch provider {
	case "adguard-vpn", "adguard":
		provider = "adguard-vpn"
		proxyURL = envOr("RIVULET_ADGUARD_PROXY", "socks5://192.168.1.146:1081")
	case "warp", "cloudflare-warp":
		provider = "warp"
		proxyURL = envOr("RIVULET_WARP_PROXY", "socks5://192.168.1.146:1080")
	case "custom":
		proxyURL = strings.TrimSpace(os.Getenv("RIVULET_BT_PROXY"))
	case "none", "off", "disabled":
		provider = "none"
		proxyURL = ""
	default:
		// Treat unknown value as custom URL if it looks like a proxy URL.
		if strings.Contains(provider, "://") {
			proxyURL = strings.TrimSpace(os.Getenv("RIVULET_VPN_PROVIDER"))
			provider = "custom"
		} else {
			proxyURL = strings.TrimSpace(os.Getenv("RIVULET_BT_PROXY"))
		}
	}
	return provider, proxyURL
}

func maskProxyURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.UserPassword(u.User.Username(), "****")
		}
	}
	return u.String()
}

// SOCKS5 TCP dialer supporting optional RFC 1929 username/password auth and remote DNS (ATYP=0x03).
func dialSOCKS5(ctx context.Context, proxyAddr, user, pass, addr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}
	if len(host) > 255 {
		return nil, errors.New("hostname too long")
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("connect proxy %s: %w", proxyAddr, err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}

	// Greeting
	if user != "" {
		_, err = conn.Write([]byte{0x05, 0x02, 0x00, 0x02})
	} else {
		_, err = conn.Write([]byte{0x05, 0x01, 0x00})
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp[0] != 0x05 {
		_ = conn.Close()
		return nil, fmt.Errorf("invalid socks5 version: %x", resp[0])
	}
	if resp[1] == 0x02 {
		if len(user) > 255 || len(pass) > 255 {
			_ = conn.Close()
			return nil, errors.New("socks5 credentials too long")
		}
		buf := make([]byte, 0, 3+len(user)+len(pass))
		buf = append(buf, 0x01, byte(len(user)))
		buf = append(buf, user...)
		buf = append(buf, byte(len(pass)))
		buf = append(buf, pass...)
		if _, err := conn.Write(buf); err != nil {
			_ = conn.Close()
			return nil, err
		}
		ar := make([]byte, 2)
		if _, err := io.ReadFull(conn, ar); err != nil {
			_ = conn.Close()
			return nil, err
		}
		if ar[1] != 0x00 {
			_ = conn.Close()
			return nil, errors.New("socks5 authentication failed")
		}
	} else if resp[1] != 0x00 {
		_ = conn.Close()
		return nil, fmt.Errorf("socks5 auth method rejected: %x", resp[1])
	}

	// CONNECT request
	req := make([]byte, 0, 7+len(host))
	req = append(req, 0x05, 0x01, 0x00, 0x03, byte(len(host)))
	req = append(req, host...)
	var pbuf [2]byte
	binary.BigEndian.PutUint16(pbuf[:], uint16(portNum))
	req = append(req, pbuf[:]...)
	if _, err := conn.Write(req); err != nil {
		_ = conn.Close()
		return nil, err
	}

	hdr := make([]byte, 4)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if hdr[1] != 0x00 {
		_ = conn.Close()
		return nil, fmt.Errorf("socks5 connect failed: code %d", hdr[1])
	}
	var discard int
	switch hdr[3] {
	case 0x01:
		discard = 4 + 2
	case 0x04:
		discard = 16 + 2
	case 0x03:
		lb := make([]byte, 1)
		if _, err := io.ReadFull(conn, lb); err != nil {
			_ = conn.Close()
			return nil, err
		}
		discard = int(lb[0]) + 2
	default:
		_ = conn.Close()
		return nil, fmt.Errorf("unknown atyp %d", hdr[3])
	}
	if _, err := io.CopyN(io.Discard, conn, int64(discard)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func (g *vpnGate) probe() vpnStatus {
	st := vpnStatus{
		Mode:      g.mode,
		Provider:  g.provider,
		ProxyURL:  maskProxyURL(g.proxyURL),
		Required:  g.required,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if g.mode == "off" || g.mode == "none" {
		st.OK = !g.required
		if g.required {
			st.Error = "RIVULET_VPN_REQUIRED=true, but RIVULET_VPN_MODE=off"
		}
		return st
	}
	if g.mode == "tunnel" {
		client := &http.Client{Timeout: 8 * time.Second}
		resp, err := client.Get(strings.TrimRight(g.sidecarURL, "/") + "/status")
		if err != nil {
			st.OK = false
			st.Error = "VPN sidecar unreachable: " + err.Error()
			return st
		}
		defer resp.Body.Close()
		var raw struct {
			OK         bool   `json:"ok"`
			KillSwitch bool   `json:"kill_switch"`
			TunnelIf   string `json:"tunnel_if"`
			ExitIP     string `json:"exit_ip"`
			Loc        string `json:"loc"`
			Colo       string `json:"colo"`
			LatencyMs  int64  `json:"latency_ms"`
			Error      string `json:"error"`
			CheckedAt  string `json:"checked_at"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			st.OK = false
			st.Error = "Invalid sidecar status: " + err.Error()
			return st
		}
		st.OK = raw.OK
		st.KillSwitch = raw.KillSwitch
		st.TunnelIf = raw.TunnelIf
		st.ExitIP = raw.ExitIP
		st.Loc = raw.Loc
		st.Colo = raw.Colo
		st.LatencyMs = raw.LatencyMs
		st.Error = raw.Error
		if raw.CheckedAt != "" {
			st.CheckedAt = raw.CheckedAt
		}
		return st
	}
	if g.provider == "none" {
		st.OK = !g.required
		if g.required {
			st.Error = "RIVULET_VPN_REQUIRED=true, but RIVULET_VPN_PROVIDER=none"
		}
		return st
	}
	if g.proxyURL == "" {
		st.OK = false
		st.Error = "No VPN proxy URL configured for provider " + g.provider
		return st
	}

	u, err := url.Parse(g.proxyURL)
	if err != nil {
		st.OK = false
		st.Error = "Invalid proxy URL: " + err.Error()
		return st
	}

	tr := &http.Transport{DisableKeepAlives: true}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		user, pass := "", ""
		if u.User != nil {
			user = u.User.Username()
			pass, _ = u.User.Password()
		}
		addr := u.Host
		tr.DialContext = func(ctx context.Context, network, target string) (net.Conn, error) {
			return dialSOCKS5(ctx, addr, user, pass, target)
		}
	case "http", "https":
		tr.Proxy = http.ProxyURL(u)
	default:
		st.OK = false
		st.Error = "Unsupported proxy scheme: " + u.Scheme
		return st
	}

	client := &http.Client{Timeout: 6 * time.Second, Transport: tr}
	start := time.Now()
	resp, err := client.Get("https://cloudflare.com/cdn-cgi/trace")
	st.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		st.OK = false
		st.Error = err.Error()
		return st
	}
	defer resp.Body.Close()

	raw := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 8192))
	for sc.Scan() {
		if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok {
			raw[k] = v
		}
	}
	st.ExitIP = raw["ip"]
	st.Loc = raw["loc"]
	st.Colo = raw["colo"]
	if g.provider == "warp" && raw["warp"] != "on" && raw["warp"] != "plus" {
		st.OK = false
		st.Error = "WARP proxy reachable, but warp=" + raw["warp"]
		return st
	}
	if st.ExitIP == "" {
		st.OK = false
		st.Error = "Empty trace response from VPN proxy"
		return st
	}
	st.OK = true
	return st
}

func (g *vpnGate) refresh() vpnStatus {
	st := g.probe()
	g.mu.Lock()
	prev := g.status
	g.status = st
	g.mu.Unlock()
	if prev.CheckedAt == "" || prev.OK != st.OK {
		log.Printf("vpn-gate [%s] required=%v ok=%v ip=%s err=%s", st.Provider, st.Required, st.OK, st.ExitIP, st.Error)
	}
	return st
}

func (g *vpnGate) current() vpnStatus {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.status
}

func (g *vpnGate) startLoop() {
	g.refresh()
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for range t.C {
			g.refresh()
		}
	}()
}

func main() {
	staticDir := envOr("STATIC_DIR", "/usr/share/nginx/html")
	engineURLStr := envOr("ENGINE_URL", "http://vpn:11470")
	engineURL, err := url.Parse(engineURLStr)
	if err != nil {
		log.Fatalf("invalid ENGINE_URL: %v", err)
	}
	sidecarURLStr := envOr("VPN_SIDECAR_URL", "http://vpn:7703")
	sidecarURL, err := url.Parse(sidecarURLStr)
	if err != nil {
		log.Fatalf("invalid VPN_SIDECAR_URL: %v", err)
	}
	mode := strings.ToLower(envOr("RIVULET_VPN_MODE", "tunnel"))
	provider, proxyURL := resolveProvider()
	required := parseBool(envOr("RIVULET_VPN_REQUIRED", "true"), true)

	gate := &vpnGate{
		mode:       mode,
		provider:   provider,
		proxyURL:   proxyURL,
		sidecarURL: sidecarURLStr,
		required:   required,
	}
	gate.startLoop()

	vpnRP := httputil.NewSingleHostReverseProxy(sidecarURL)
	vpnOrigDir := vpnRP.Director
	vpnRP.Director = func(req *http.Request) {
		vpnOrigDir(req)
		req.URL.Path = strings.TrimPrefix(req.URL.Path, "/vpn")
		if req.URL.Path == "" {
			req.URL.Path = "/"
		}
		req.URL.RawPath = ""
	}

	rp := httputil.NewSingleHostReverseProxy(engineURL)
	rp.FlushInterval = -1
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		origHost := req.Host
		origDirector(req)
		req.Host = origHost
		req.Header.Set("X-Forwarded-Host", origHost)
		if req.TLS != nil {
			req.Header.Set("X-Forwarded-Proto", "https")
		} else if req.Header.Get("X-Forwarded-Proto") == "" {
			req.Header.Set("X-Forwarded-Proto", "http")
		}
	}

	fileServer := http.FileServer(http.Dir(staticDir))

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/health":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": appVersion})
			return
		case "/vpn-status":
			var st vpnStatus
			if r.URL.Query().Get("refresh") == "1" {
				st = gate.refresh()
			} else {
				st = gate.current()
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(st)
			return
		}

		// Always allow /vpn/ tunnel control UI (even when blocked!) so user can sign in or reconnect
		if r.URL.Path == "/vpn" {
			http.Redirect(w, r, "/vpn/", http.StatusFound)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/vpn/") {
			vpnRP.ServeHTTP(w, r)
			return
		}

		// Fail-closed kill switch when VPN is required and currently down
		st := gate.current()
		if gate.required && !st.OK {
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusServiceUnavailable)
			if r.URL.Path == "/" || r.URL.Path == "/index.html" || strings.Contains(r.Header.Get("Accept"), "text/html") {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, renderBlockedHTML(st))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":    "VPN required but unavailable",
				"provider": st.Provider,
				"proxy":    st.ProxyURL,
				"detail":   st.Error,
			})
			return
		}

		// Static Stremio Web assets (only serve when file exists on disk; otherwise proxy to Rivulet Engine)
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
			return
		}

		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
			if clean != "." && !strings.HasPrefix(clean, "..") {
				full := filepath.Join(staticDir, clean)
				if info, err := os.Stat(full); err == nil && !info.IsDir() {
					fileServer.ServeHTTP(w, r)
					return
				}
			}
		}

		rp.ServeHTTP(w, r)
	})

	// Listen on both 11472 (Stremio Web UI + API) and 11470 (direct EngineFS API, also VPN-gated!)
	go func() {
		log.Printf("stremio-web-gate %s listening on :11470 (API, engine=%s, vpn=%s, required=%v)", appVersion, engineURLStr, provider, required)
		if err := http.ListenAndServe(":11470", handler); err != nil {
			log.Fatalf("listen :11470: %v", err)
		}
	}()
	log.Printf("stremio-web-gate %s listening on :11472 (Web UI + API, engine=%s, vpn=%s, required=%v)", appVersion, engineURLStr, provider, required)
	if err := http.ListenAndServe(":11472", handler); err != nil {
		log.Fatalf("listen :11472: %v", err)
	}
}

func renderBlockedHTML(st vpnStatus) string {
	detail := html.EscapeString(st.Error)
	if detail == "" {
		detail = "Selected VPN proxy is unreachable or disconnected."
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Rivulet Blocked — VPN Required</title>
<style>
  body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0e14;color:#eef2f7;font-family:ui-sans-serif,system-ui,-apple-system,sans-serif;padding:24px}
  .card{max-width:560px;width:100%%;background:#131823;border:1px solid rgba(239,68,68,.45);border-radius:18px;padding:28px;box-shadow:0 20px 60px rgba(0,0,0,.45)}
  .pill{display:inline-block;padding:5px 12px;border-radius:999px;font-size:12px;font-weight:700;letter-spacing:.05em;text-transform:uppercase;color:#fca5a5;background:rgba(239,68,68,.15);border:1px solid rgba(239,68,68,.35)}
  h1{margin:14px 0 8px;font-size:22px}
  p{color:#94a3b8;line-height:1.5;font-size:14px;margin:8px 0}
  .meta{background:#0b1018;border:1px solid #232b3d;border-radius:12px;padding:12px 14px;margin:14px 0;font-family:ui-monospace,monospace;font-size:12.5px;color:#e2e8f0;word-break:break-word}
  button{background:#ef4444;color:#fff;border:0;border-radius:10px;padding:10px 16px;font-weight:700;cursor:pointer;font-size:13px}
  button:hover{filter:brightness(1.08)}
</style>
</head>
<body>
<div class="card">
  <span class="pill">VPN Required • Blocked</span>
  <h1>Rivulet Engine is paused</h1>
  <p><code>RIVULET_VPN_REQUIRED</code> is enabled, and the selected VPN (<strong>%s</strong>) is not connected. Traffic is blocked so it will not run without VPN.</p>
  <div class="meta">Mode: %s | Provider: %s | Kill switch: %v<br>Reason: %s</div>
  <div style="display:flex;gap:10px;align-items:center;margin-top:14px;flex-wrap:wrap">
    <button onclick="checkNow()">Retry Now</button>
    <a href="/vpn/" style="background:#1e293b;color:#eef2f7;border:1px solid #334155;border-radius:10px;padding:10px 16px;font-weight:700;text-decoration:none;font-size:13px">Open VPN Tunnel Panel</a>
    <span style="font-size:12px;color:#64748b">Auto-checking every 5 seconds…</span>
  </div>
</div>
<script>
async function checkNow(){
  try{
    const d = await (await fetch('/vpn-status?refresh=1')).json();
    if(d.ok) location.reload();
  }catch(e){}
}
setInterval(async ()=>{
  try{
    const d = await (await fetch('/vpn-status')).json();
    if(d.ok) location.reload();
  }catch(e){}
}, 5000);
</script>
</body>
</html>`, html.EscapeString(st.Provider), html.EscapeString(st.Mode), html.EscapeString(st.Provider), st.KillSwitch, detail)
}
