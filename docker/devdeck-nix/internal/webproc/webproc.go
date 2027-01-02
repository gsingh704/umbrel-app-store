package webproc

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"devdeck/internal/store"
)

var safeNameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

type proc struct {
	name   string
	port   int
	cmd    *exec.Cmd
	rawCmd string
	proxy  *httputil.ReverseProxy
}

// Manager lazily launches native web dev apps (code-server, opencode web,
// filebrowser, dufs, glances, jupyter, marimo) bound to 127.0.0.1 and
// reverse-proxies them through DevDeck Nix's single port (including WebSockets).
type Manager struct {
	mu    sync.Mutex
	procs map[string]*proc
}

func NewManager() *Manager {
	return &Manager{procs: map[string]*proc{}}
}

func (m *Manager) Stop(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.procs[name]
	if !ok {
		return false
	}
	killProcGroup(p.cmd)
	delete(m.procs, name)
	return true
}

func (m *Manager) ActiveNames() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.procs))
	for k, p := range m.procs {
		if portOpen(p.port) {
			out = append(out, k)
		}
	}
	return out
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, p := range m.procs {
		killProcGroup(p.cmd)
		delete(m.procs, k)
	}
}

// ReadLog returns the tail of the app's stdout/stderr log file if present.
func (m *Manager) ReadLog(name string, maxLines int) (string, error) {
	if !safeNameRe.MatchString(name) {
		return "", fmt.Errorf("invalid app name")
	}
	if maxLines <= 0 {
		maxLines = 200
	}
	b, err := os.ReadFile("/tmp/devdeck-web-" + name + ".log")
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n"), nil
}

func killProcGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	// Negative PID kills the entire process group (e.g. bash + code-server + node children).
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); err != nil {
		_ = cmd.Process.Kill()
		return
	}
	time.AfterFunc(2*time.Second, func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	})
}

func (m *Manager) Serve(w http.ResponseWriter, r *http.Request, name, rawCmd string, port int, envOverrides []string) {
	if !safeNameRe.MatchString(name) {
		http.Error(w, "invalid app name", http.StatusBadRequest)
		return
	}
	if port <= 0 {
		http.Error(w, "web app port not configured", http.StatusBadRequest)
		return
	}
	p, err := m.ensure(name, rawCmd, port, envOverrides)
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, `<!doctype html><html><body style="background:#0b0b0d;color:#f4f4f5;font-family:ui-monospace,monospace;padding:32px;line-height:1.5"><h2>%s</h2><p>Could not start web app on port %d:</p><pre style="background:#141418;border:1px solid #24242b;border-radius:8px;padding:14px;overflow-x:auto;white-space:pre-wrap">%s</pre><p><a style="color:#38bdf8" href="../../">← Back to DevDeck Nix</a></p></body></html>`,
			html.EscapeString(name), port, html.EscapeString(err.Error()))
		return
	}
	p.proxy.ServeHTTP(w, r)
}

func (m *Manager) ensure(name, rawCmd string, port int, envOverrides []string) (*proc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if p, ok := m.procs[name]; ok && portOpen(p.port) {
		return p, nil
	}

	if !portOpen(port) {
		cmdStr := strings.TrimSpace(rawCmd)
		if cmdStr == "" {
			return nil, fmt.Errorf("no launch command configured for %s", name)
		}
		bin := strings.Fields(cmdStr)[0]
		if _, err := exec.LookPath(bin); err != nil {
			return nil, fmt.Errorf("%s is not installed yet in your active Nix generation.\n\nOpen DevDeck Nix -> click Rebuild to build flake.nix and install %s.\nIf the last rebuild failed, open Build logs to see the Nix error.", bin, name)
		}
		logPath := "/tmp/devdeck-web-" + name + ".log"
		logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		// Use `bash -c` (NOT `-lc`) so Debian's /etc/profile does not overwrite PATH
		// and strip /data/profile/bin or /nix/store/... binaries!
		cmd := exec.Command("bash", "-c", cmdStr)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		// Override DevDeck Nix's own PORT=7691 with the app's loopback port so Node/code-server
		// never collides with 127.0.0.1:7691.
		env := store.MergeEnv(os.Environ(), envOverrides)
		env = store.MergeEnv(env, []string{fmt.Sprintf("PORT=%d", port)})
		cmd.Env = env
		if logFile != nil {
			cmd.Stdout = logFile
			cmd.Stderr = logFile
		}
		if err := cmd.Start(); err != nil {
			if logFile != nil {
				_ = logFile.Close()
			}
			return nil, err
		}
		go func(n string, c *exec.Cmd, lf *os.File) {
			_ = c.Wait()
			if lf != nil {
				_ = lf.Close()
			}
			m.mu.Lock()
			if cur, ok := m.procs[n]; ok && cur.cmd == c {
				delete(m.procs, n)
			}
			m.mu.Unlock()
		}(name, cmd, logFile)

		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if portOpen(port) {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if !portOpen(port) {
			killProcGroup(cmd)
			tail := ""
			if b, err := os.ReadFile(logPath); err == nil && len(b) > 0 {
				lines := strings.Split(strings.TrimSpace(string(b)), "\n")
				if len(lines) > 20 {
					lines = lines[len(lines)-20:]
				}
				tail = "\n\n" + strings.Join(lines, "\n")
			}
			return nil, fmt.Errorf("%s did not start listening on 127.0.0.1:%d within 30s%s", bin, port, tail)
		}

		target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
		rp := makeProxy(target, name, rawCmd)
		p := &proc{name: name, port: port, cmd: cmd, rawCmd: rawCmd, proxy: rp}
		m.procs[name] = p
		return p, nil
	}

	target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	p := &proc{name: name, port: port, rawCmd: rawCmd, proxy: makeProxy(target, name, rawCmd)}
	m.procs[name] = p
	return p, nil
}

func shouldKeepPrefix(name, rawCmd string) bool {
	prefix := "/web/" + name
	if strings.Contains(rawCmd, prefix) {
		return true
	}
	switch name {
	case "filebrowser", "filebrowser-bin", "dufs", "dufs-bin", "jupyter", "jupyterlab":
		return true
	default:
		return false
	}
}

func makeProxy(target *url.URL, name, rawCmd string) *httputil.ReverseProxy {
	prefix := "/web/" + name
	keepPrefix := shouldKeepPrefix(name, rawCmd)
	rp := httputil.NewSingleHostReverseProxy(target)
	orig := rp.Director
	rp.Director = func(req *http.Request) {
		origProto := "http"
		if req.TLS != nil {
			origProto = "https"
		} else if xfProto := req.Header.Get("X-Forwarded-Proto"); xfProto != "" {
			origProto = xfProto
		}
		orig(req)
		if !keepPrefix {
			req.URL.Path = strings.TrimPrefix(req.URL.Path, prefix)
			if req.URL.Path == "" {
				req.URL.Path = "/"
			}
			req.URL.RawPath = ""
		}
		req.Header.Set("X-Forwarded-Prefix", prefix)
		req.Header.Set("X-Forwarded-Proto", origProto)
		// Clear Forwarded and X-Forwarded-Host and align Origin with target.Host so
		// WebSocket origin checks (code-server, jupyter, marimo, opencode) always see
		// Host == Origin regardless of LAN IP, Tailscale IP, or upstream app_proxy headers.
		req.Header.Del("Forwarded")
		req.Header.Del("X-Forwarded-Host")
		if req.Header.Get("Origin") != "" {
			req.Header.Set("Origin", target.Scheme+"://"+target.Host)
		}
		req.Host = target.Host
	}
	rp.ModifyResponse = func(resp *http.Response) error {
		if loc := resp.Header.Get("Location"); loc != "" && !keepPrefix {
			if strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") && !strings.HasPrefix(loc, prefix+"/") && loc != prefix {
				resp.Header.Set("Location", prefix+loc)
			}
		}
		return nil
	}
	return rp
}

func portOpen(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 150*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}
