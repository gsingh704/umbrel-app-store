package gui

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"devdeck/internal/store"
	"strings"
	"sync"
	"time"
)

const (
	display    = ":1"
	vncAddr    = "127.0.0.1:5900"
	novncDir   = "/usr/share/novnc"
	wsMagicKey = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
)

// Manager lazily starts a single shared Xvfb + openbox + x11vnc desktop
// bound to 127.0.0.1:5900, and bridges noVNC WebSockets over DevDeck's port.
type Manager struct {
	mu      sync.Mutex
	xvfb    *exec.Cmd
	wm      *exec.Cmd
	vnc     *exec.Cmd
	started bool
}

func NewManager() *Manager { return &Manager{} }

func (m *Manager) Available() bool {
	if _, err := exec.LookPath("Xvfb"); err != nil {
		return false
	}
	if _, err := exec.LookPath("x11vnc"); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(novncDir, "vnc.html")); err != nil {
		return false
	}
	return true
}

func (m *Manager) EnsureDesktop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.started && portOpen(vncAddr) {
		return nil
	}
	m.stopLocked()

	// Remove stale X1 lock if present
	_ = os.Remove("/tmp/.X1-lock")
	_ = os.Remove("/tmp/.X11-unix/X1")

	xvfb := exec.Command("Xvfb", display, "-screen", "0", "1440x900x24", "-ac", "+extension", "GLX", "+render", "-noreset")
	if err := xvfb.Start(); err != nil {
		return fmt.Errorf("start Xvfb: %w", err)
	}
	m.xvfb = xvfb

	// Wait briefly for X11 socket
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("/tmp/.X11-unix/X1"); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	env := append(os.Environ(), "DISPLAY="+display)
	if _, err := exec.LookPath("openbox"); err == nil {
		wm := exec.Command("openbox")
		wm.Env = env
		if err := wm.Start(); err == nil {
			m.wm = wm
		}
	}

	vnc := exec.Command("x11vnc",
		"-display", display,
		"-localhost",
		"-rfbport", "5900",
		"-forever",
		"-shared",
		"-nopw",
		"-quiet",
	)
	vnc.Env = env
	if err := vnc.Start(); err != nil {
		m.stopLocked()
		return fmt.Errorf("start x11vnc: %w", err)
	}
	m.vnc = vnc

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if portOpen(vncAddr) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	m.started = true
	return nil
}

// LaunchApp starts a GUI application on DISPLAY=:1, auto-passing --no-sandbox
// for Electron/Chromium apps that crash under unprivileged container sandboxes.
func (m *Manager) LaunchApp(pkg, rawCmd string, envOverrides []string) error {
	if err := m.EnsureDesktop(); err != nil {
		return err
	}
	cmdStr := strings.TrimSpace(rawCmd)
	if cmdStr == "" {
		cmdStr = pkg
	}
	script := fmt.Sprintf(`
PKG=%q
CMD=%q
BIN="${CMD%%%% *}"
ARGS=""
if [ "$CMD" != "$BIN" ]; then ARGS="${CMD#* }"; fi

if ! command -v "$BIN" >/dev/null 2>&1; then
  if command -v pacman >/dev/null 2>&1 && pacman -Q "$PKG" >/dev/null 2>&1; then
    REAL="$(pacman -Ql "$PKG" 2>/dev/null | awk '{print $2}' | grep -E '^/usr/(local/)?bin/.+' | head -n 1)"
    if [ -n "$REAL" ]; then BIN="$REAL"; fi
  fi
fi

# Auto-add --no-sandbox for Electron / Chromium apps inside containers
EXTRA=""
REALPATH="$(command -v "$BIN" 2>/dev/null || echo "$BIN")"
if [ -f "/opt/$PKG/chrome-sandbox" ] || [ -f "/opt/Antigravity/chrome-sandbox" ] || \
   echo "$REALPATH" | grep -qiE 'antigravity|electron|code|codium|brave|chromium|chrome|discord|slack|obsidian'; then
  EXTRA="--no-sandbox --disable-dev-shm-usage"
fi

export DISPLAY=%s
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/tmp/runtime-$(id -u)}"
mkdir -p "$XDG_RUNTIME_DIR"
if [ -n "$ARGS" ]; then
  nohup bash -c 'exec "$1" '"$EXTRA"' '"$ARGS" _ "$BIN" >/tmp/devdeck-gui-"$PKG".log 2>&1 &
else
  nohup "$BIN" $EXTRA >/tmp/devdeck-gui-"$PKG".log 2>&1 &
fi
`, pkg, cmdStr, display)

	c := exec.Command("bash", "-c", script)
	c.Env = store.MergeEnv(os.Environ(), append(append([]string(nil), envOverrides...), "DISPLAY="+display))
	return c.Run()
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *Manager) stopLocked() {
	for _, c := range []*exec.Cmd{m.vnc, m.wm, m.xvfb} {
		if c != nil && c.Process != nil {
			_ = c.Process.Kill()
		}
	}
	m.vnc, m.wm, m.xvfb = nil, nil, nil
	m.started = false
}

// ServeStatic serves the bundled noVNC web client under /gui/.
func (m *Manager) ServeStatic(w http.ResponseWriter, r *http.Request) {
	if !m.Available() {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `<!doctype html><html><body style="background:#0b0b0d;color:#f4f4f5;font-family:monospace;padding:32px"><h2>GUI desktop unavailable</h2><p>Run DevDeck inside its Arch container (with Xvfb, openbox, x11vnc, and noVNC) to open GUI apps in the browser.</p></body></html>`)
		return
	}
	if err := m.EnsureDesktop(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.StripPrefix("/gui/", http.FileServer(http.Dir(novncDir))).ServeHTTP(w, r)
}

// ServeWebsockify is a zero-dependency RFC 6455 binary WebSocket <-> VNC TCP bridge.
func (m *Manager) ServeWebsockify(w http.ResponseWriter, r *http.Request) {
	if !m.Available() {
		http.Error(w, "GUI stack not available", http.StatusServiceUnavailable)
		return
	}
	if err := m.EnsureDesktop(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
		return
	}

	tcpConn, err := net.DialTimeout("tcp", vncAddr, 3*time.Second)
	if err != nil {
		http.Error(w, "VNC backend unavailable: "+err.Error(), http.StatusBadGateway)
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = tcpConn.Close()
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	wsConn, bufrw, err := hj.Hijack()
	if err != nil {
		_ = tcpConn.Close()
		return
	}

	sum := sha1.Sum([]byte(key + wsMagicKey))
	accept := base64.StdEncoding.EncodeToString(sum[:])

	protoHeader := ""
	if proto := r.Header.Get("Sec-WebSocket-Protocol"); proto != "" {
		first := strings.TrimSpace(strings.Split(proto, ",")[0])
		if first != "" {
			protoHeader = "Sec-WebSocket-Protocol: " + first + "\r\n"
		}
	}
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n" +
		protoHeader + "\r\n"
	if _, err := wsConn.Write([]byte(resp)); err != nil {
		_ = wsConn.Close()
		_ = tcpConn.Close()
		return
	}

	var writeMu sync.Mutex
	done := make(chan struct{})
	closeOnce := sync.Once{}
	cleanup := func() {
		closeOnce.Do(func() {
			close(done)
			_ = wsConn.Close()
			_ = tcpConn.Close()
		})
	}

	// TCP (x11vnc) -> WebSocket (browser)
	go func() {
		defer cleanup()
		buf := make([]byte, 32*1024)
		for {
			n, err := tcpConn.Read(buf)
			if n > 0 {
				writeMu.Lock()
				werr := writeWSFrame(wsConn, 0x2, buf[:n])
				writeMu.Unlock()
				if werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// WebSocket (browser) -> TCP (x11vnc)
	go func() {
		defer cleanup()
		br := bufrw.Reader
		for {
			op, payload, err := readWSFrame(br)
			if err != nil {
				return
			}
			switch op {
			case 0x8: // close
				return
			case 0x9: // ping -> pong
				writeMu.Lock()
				_ = writeWSFrame(wsConn, 0xA, payload)
				writeMu.Unlock()
			case 0x1, 0x2, 0x0: // text/binary/continuation
				if len(payload) > 0 {
					if _, err := tcpConn.Write(payload); err != nil {
						return
					}
				}
			}
		}
	}()

	<-done
}

func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	b0, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	b1, err := r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	op := b0 & 0x0F
	masked := (b1 & 0x80) != 0
	length := uint64(b1 & 0x7F)
	switch length {
	case 126:
		var ext uint16
		if err := binary.Read(r, binary.BigEndian, &ext); err != nil {
			return 0, nil, err
		}
		length = uint64(ext)
	case 127:
		if err := binary.Read(r, binary.BigEndian, &length); err != nil {
			return 0, nil, err
		}
	}
	if length > 16*1024*1024 {
		return 0, nil, fmt.Errorf("frame too large")
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(r, maskKey[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}
	}
	return op, payload, nil
}

func writeWSFrame(w io.Writer, op byte, payload []byte) error {
	header := []byte{0x80 | op}
	n := len(payload)
	switch {
	case n <= 125:
		header = append(header, byte(n))
	case n <= 65535:
		header = append(header, 126, byte(n>>8), byte(n))
	default:
		header = append(header, 127,
			byte(n>>56), byte(n>>48), byte(n>>40), byte(n>>32),
			byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	if n > 0 {
		_, err := w.Write(payload)
		return err
	}
	return nil
}

func portOpen(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}
