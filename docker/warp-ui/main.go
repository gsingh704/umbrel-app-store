package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const appVersion = "0.1.0"

type TraceStatus struct {
	OK        bool              `json:"ok"`
	Warp      string            `json:"warp"`
	IP        string            `json:"ip"`
	Colo      string            `json:"colo"`
	Loc       string            `json:"loc"`
	TLS       string            `json:"tls"`
	LatencyMs int64             `json:"latency_ms"`
	ProxyAddr string            `json:"proxy_addr"`
	ProxyPort string            `json:"proxy_port"`
	Error     string            `json:"error,omitempty"`
	CheckedAt string            `json:"checked_at"`
	Raw       map[string]string `json:"raw,omitempty"`
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// Minimal SOCKS5 TCP dialer with remote DNS resolution (ATYP=0x03 domain).
func dialSOCKS5(ctx context.Context, proxyAddr, network, addr string) (net.Conn, error) {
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

	// Greeting: SOCKS5, 1 method, no-auth (0x00)
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp[0] != 0x05 || resp[1] != 0x00 {
		_ = conn.Close()
		return nil, fmt.Errorf("socks5 auth rejected: %x %x", resp[0], resp[1])
	}

	// CONNECT request with domain name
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

func checkTrace(proxyAddr, proxyPort string) TraceStatus {
	st := TraceStatus{
		Warp:      "unknown",
		ProxyAddr: proxyAddr,
		ProxyPort: proxyPort,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}
	start := time.Now()
	client := &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialSOCKS5(ctx, proxyAddr, network, addr)
			},
			DisableKeepAlives: true,
		},
	}
	resp, err := client.Get("https://cloudflare.com/cdn-cgi/trace")
	st.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		st.Error = err.Error()
		st.Warp = "error"
		return st
	}
	defer resp.Body.Close()

	raw := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 8192))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if k, v, ok := strings.Cut(line, "="); ok {
			raw[k] = v
		}
	}
	st.Raw = raw
	st.Warp = raw["warp"]
	st.IP = raw["ip"]
	st.Colo = raw["colo"]
	st.Loc = raw["loc"]
	st.TLS = raw["tls"]
	st.OK = st.Warp == "on" || st.Warp == "plus"
	if st.Warp == "" {
		st.Warp = "off"
	}
	return st
}

func main() {
	port := envOr("PORT", "7701")
	proxyAddr := envOr("WARP_PROXY_ADDR", "warp:1080")
	proxyPort := envOr("WARP_PROXY_PORT", "1080")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": appVersion})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(checkTrace(proxyAddr, proxyPort))
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, indexHTML)
	})

	log.Printf("warp-ui %s listening on :%s (proxy=%s)", appVersion, port, proxyAddr)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Cloudflare WARP Proxy</title>
<style>
  :root { color-scheme: dark; --bg:#0b0e14; --card:#131823; --border:#232b3d; --text:#eef2f7; --muted:#94a3b8; --accent:#f97316; --ok:#22c55e; --warn:#f59e0b; --err:#ef4444; }
  * { box-sizing: border-box; }
  body { margin:0; font-family: ui-sans-serif, system-ui, -apple-system, sans-serif; background:var(--bg); color:var(--text); min-height:100vh; display:flex; align-items:center; justify-content:center; padding:24px; }
  .wrap { width:100%; max-width:680px; display:flex; flex-direction:column; gap:16px; }
  .header { display:flex; align-items:center; justify-content:space-between; gap:12px; flex-wrap:wrap; }
  .title { display:flex; align-items:center; gap:12px; }
  .badge-icon { width:40px; height:40px; border-radius:12px; background:linear-gradient(135deg,#f97316,#fb923c); display:grid; place-items:center; font-weight:800; color:#0b0e14; }
  h1 { margin:0; font-size:20px; }
  .sub { margin:2px 0 0; font-size:13px; color:var(--muted); }
  .pill { padding:6px 12px; border-radius:999px; font-size:12px; font-weight:700; letter-spacing:0.04em; text-transform:uppercase; border:1px solid var(--border); background:var(--card); }
  .pill.on { color:#86efac; border-color:rgba(34,197,94,.4); background:rgba(34,197,94,.12); }
  .pill.off { color:#fca5a5; border-color:rgba(239,68,68,.4); background:rgba(239,68,68,.12); }
  .pill.wait { color:#fcd34d; border-color:rgba(245,158,11,.4); background:rgba(245,158,11,.12); }
  .card { background:var(--card); border:1px solid var(--border); border-radius:16px; padding:18px; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(140px,1fr)); gap:12px; }
  .metric { background:#0f141e; border:1px solid var(--border); border-radius:12px; padding:12px; }
  .label { font-size:11px; text-transform:uppercase; letter-spacing:.05em; color:var(--muted); margin-bottom:4px; }
  .val { font-size:15px; font-weight:600; font-family: ui-monospace, SFMono-Regular, monospace; word-break:break-all; }
  .row { display:flex; align-items:center; justify-content:space-between; gap:10px; background:#0f141e; border:1px solid var(--border); border-radius:10px; padding:10px 12px; margin-top:8px; }
  .row code { font-size:13px; color:#e2e8f0; overflow-x:auto; }
  button { background:#1e293b; color:var(--text); border:1px solid var(--border); border-radius:8px; padding:6px 12px; font-size:12px; font-weight:600; cursor:pointer; white-space:nowrap; }
  button:hover { background:#334155; }
  button.primary { background:var(--accent); color:#0b0e14; border-color:var(--accent); }
  button.primary:hover { filter:brightness(1.08); }
  .note { font-size:12.5px; line-height:1.5; color:var(--muted); margin:0; }
  .note strong { color:#e2e8f0; }
  .err { color:#fca5a5; font-size:12.5px; margin-top:10px; font-family:ui-monospace,monospace; }
  .footer { display:flex; justify-content:space-between; align-items:center; font-size:12px; color:var(--muted); }
</style>
</head>
<body>
<div class="wrap">
  <div class="header">
    <div class="title">
      <div class="badge-icon">W</div>
      <div>
        <h1>Cloudflare WARP Proxy</h1>
        <p class="sub">SOCKS5 &amp; HTTP proxy gateway (port <span id="pport">1080</span>)</p>
      </div>
    </div>
    <div style="display:flex;gap:8px;align-items:center;">
      <span id="statusPill" class="pill wait">Checking…</span>
      <button class="primary" onclick="refresh()">Refresh</button>
    </div>
  </div>

  <div class="card">
    <div class="grid">
      <div class="metric"><div class="label">Exit IP</div><div class="val" id="ip">—</div></div>
      <div class="metric"><div class="label">Location</div><div class="val" id="loc">—</div></div>
      <div class="metric"><div class="label">Cloudflare Colo</div><div class="val" id="colo">—</div></div>
      <div class="metric"><div class="label">Latency</div><div class="val" id="lat">—</div></div>
    </div>
    <div id="errBox" class="err" style="display:none;"></div>
  </div>

  <div class="card">
    <div class="label" style="margin-bottom:6px;">Copyable Proxy Endpoints</div>
    <div class="row"><div><div class="label">SOCKS5 (Rivulet / curl)</div><code id="socksUrl"></code></div><button onclick="copyEl('socksUrl',this)">Copy</button></div>
    <div class="row"><div><div class="label">HTTP Proxy</div><code id="httpUrl"></code></div><button onclick="copyEl('httpUrl',this)">Copy</button></div>
    <div class="row"><div><div class="label">Rivulet Env (RIVULET_BT_PROXY)</div><code id="rivuletEnv"></code></div><button onclick="copyEl('rivuletEnv',this)">Copy</button></div>
  </div>

  <div class="card">
    <p class="note"><strong>Scope note:</strong> WARP is ideal for HTTP/HTTPS APIs, debrid streams, tracker announces, and metadata fetches (<code>RIVULET_BT_PROXY</code>). It is <strong>not</strong> a kill-switched P2P VPN — raw BitTorrent peer UDP traffic bypasses SOCKS5 proxies.</p>
  </div>

  <div class="footer">
    <span id="checkedAt">Waiting for first check…</span>
    <span>Auto-refreshes every 15s</span>
  </div>
</div>
<script>
const host = location.hostname || '127.0.0.1';
function setUrls(port) {
  document.getElementById('pport').textContent = port;
  document.getElementById('socksUrl').textContent = 'socks5://' + host + ':' + port;
  document.getElementById('httpUrl').textContent = 'http://' + host + ':' + port;
  document.getElementById('rivuletEnv').textContent = 'socks5://' + host + ':' + port;
}
function copyEl(id, btn) {
  navigator.clipboard.writeText(document.getElementById(id).textContent);
  const old = btn.textContent; btn.textContent = 'Copied!';
  setTimeout(() => btn.textContent = old, 1200);
}
async function refresh() {
  const pill = document.getElementById('statusPill');
  const errBox = document.getElementById('errBox');
  try {
    const res = await fetch('/api/status');
    const d = await res.json();
    setUrls(d.proxy_port || '1080');
    document.getElementById('ip').textContent = d.ip || '—';
    document.getElementById('loc').textContent = d.loc || '—';
    document.getElementById('colo').textContent = d.colo || '—';
    document.getElementById('lat').textContent = d.latency_ms ? d.latency_ms + ' ms' : '—';
    document.getElementById('checkedAt').textContent = 'Last checked: ' + new Date(d.checked_at).toLocaleTimeString();
    if (d.ok) {
      pill.className = 'pill on';
      pill.textContent = d.warp === 'plus' ? 'WARP+ ON' : 'WARP ON';
      errBox.style.display = 'none';
    } else {
      pill.className = 'pill off';
      pill.textContent = 'WARP ' + (d.warp || 'OFF').toUpperCase();
      errBox.textContent = d.error || 'Proxy reachable, but trace returned warp=' + d.warp;
      errBox.style.display = 'block';
    }
  } catch (e) {
    pill.className = 'pill off';
    pill.textContent = 'ERROR';
    errBox.textContent = String(e);
    errBox.style.display = 'block';
  }
}
setUrls('1080');
refresh();
setInterval(refresh, 15000);
</script>
</body>
</html>
`
