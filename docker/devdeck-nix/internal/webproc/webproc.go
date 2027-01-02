package webproc

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"devdeck/internal/store"
	"strings"
	"sync"
	"time"
)

var safeNameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

type proc struct {
	name  string
	port  int
	cmd   *exec.Cmd
	proxy *httputil.ReverseProxy
}

// Manager lazily launches native web dev apps (code-server, opencode web,
// filebrowser, dufs, glances, jupyterlab, marimo) bound to 127.0.0.1 and
// reverse-proxies them through DevDeck's single port (including WebSockets).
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
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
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
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		delete(m.procs, k)
	}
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
		fmt.Fprintf(w, `<!doctype html><html><body style="background:#0b0b0d;color:#f4f4f5;font-family:monospace;padding:32px"><h2>%s</h2><p>Could not start web app on port %d:</p><pre>%s</pre><p><a style="color:#38bdf8" href="../../">Back to DevDeck</a></p></body></html>`, name, port, err.Error())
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
			return nil, fmt.Errorf("%s is not installed yet — click Rebuild in DevDeck first", bin)
		}
		logPath := "/tmp/devdeck-web-" + name + ".log"
		logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		cmd := exec.Command("bash", "-lc", cmdStr)
		// IMPORTANT: DevDeck itself sets PORT=7690 in env; override it with the web app's
		// own loopback port so Node/code-server/etc. never collide with 127.0.0.1:7690!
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
			tail := ""
			if b, err := os.ReadFile(logPath); err == nil && len(b) > 0 {
				lines := strings.Split(strings.TrimSpace(string(b)), "\n")
				if len(lines) > 15 {
					lines = lines[len(lines)-15:]
				}
				tail = "\n\n" + strings.Join(lines, "\n")
			}
			return nil, fmt.Errorf("%s did not start listening on 127.0.0.1:%d within 30s%s", bin, port, tail)
		}

		target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
		rp := makeProxy(target, name)
		p := &proc{name: name, port: port, cmd: cmd, proxy: rp}
		m.procs[name] = p
		return p, nil
	}

	target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	p := &proc{name: name, port: port, proxy: makeProxy(target, name)}
	m.procs[name] = p
	return p, nil
}

func makeProxy(target *url.URL, name string) *httputil.ReverseProxy {
	prefix := "/web/" + name
	keepPrefix := name == "filebrowser-bin" || name == "dufs" || name == "dufs-bin" || name == "jupyterlab"
	rp := httputil.NewSingleHostReverseProxy(target)
	orig := rp.Director
	rp.Director = func(req *http.Request) {
		orig(req)
		if !keepPrefix {
			req.URL.Path = strings.TrimPrefix(req.URL.Path, prefix)
			if req.URL.Path == "" {
				req.URL.Path = "/"
			}
			req.URL.RawPath = ""
		}
		req.Header.Set("X-Forwarded-Prefix", prefix)
		req.Host = target.Host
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
