package terminal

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
	"sync"
	"time"
)

var safeNameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

type session struct {
	name  string
	port  int
	cmd   *exec.Cmd
	proxy *httputil.ReverseProxy
	last  time.Time
}

// Manager runs lightweight per-app ttyd sessions directly inside the DevDeck
// container, bound strictly to 127.0.0.1 and reverse-proxied on DevDeck's port.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	ttydPath string
}

func findTTYD() string {
	if p, err := exec.LookPath("ttyd"); err == nil {
		return p
	}
	candidates := []string{
		"/usr/local/bin/ttyd",
		"/usr/bin/ttyd",
		"/home/coder/.local/bin/ttyd",
		"/home/coder/Dev/.local/bin/ttyd",
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

func NewManager() *Manager {
	return &Manager{
		sessions: map[string]*session{},
		ttydPath: findTTYD(),
	}
}

func (m *Manager) Available() bool {
	if m.ttydPath == "" {
		m.ttydPath = findTTYD()
	}
	return m.ttydPath != ""
}

func (m *Manager) Serve(w http.ResponseWriter, r *http.Request, name, appCmd, shell string, envOverrides []string) {
	if !safeNameRe.MatchString(name) {
		http.Error(w, "invalid app name", http.StatusBadRequest)
		return
	}
	if !m.Available() {
		http.Error(w, "ttyd binary not found", http.StatusServiceUnavailable)
		return
	}
	s, err := m.ensure(name, appCmd, shell, envOverrides)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to launch %s: %v", name, err), http.StatusInternalServerError)
		return
	}
	s.proxy.ServeHTTP(w, r)
}

func (m *Manager) Stop(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[name]
	if !ok {
		return false
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	delete(m.sessions, name)
	return true
}

func (m *Manager) ActiveNames() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.sessions))
	for k, s := range m.sessions {
		if s.cmd != nil && s.cmd.ProcessState == nil && portOpen(s.port) {
			out = append(out, k)
		}
	}
	return out
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		delete(m.sessions, k)
	}
}

func (m *Manager) ensure(name, appCmd, shell string, envOverrides []string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.sessions[name]; ok {
		if s.cmd.ProcessState == nil && portOpen(s.port) {
			s.last = time.Now()
			return s, nil
		}
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		delete(m.sessions, name)
	}

	port, err := freeLocalPort()
	if err != nil {
		return nil, err
	}

	if shell == "" {
		shell = "/bin/bash"
	}
	basePath := "/term/" + name
	script := buildLaunchScript(name, appCmd, shell)

	args := []string{
		"-i", "127.0.0.1",
		"-p", fmt.Sprintf("%d", port),
		"-W",
		"-b", basePath,
		"-t", "titleFixed=" + name + " — DevDeck",
		"-t", "fontSize=14",
		"-t", "disableLeaveAlert=true",
		"bash", "-c", script,
	}
	cmd := exec.Command(m.ttydPath, args...)
	cmd.Env = store.MergeEnv(os.Environ(), envOverrides)
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	go func(n string, c *exec.Cmd) {
		_ = c.Wait()
		m.mu.Lock()
		if cur, ok := m.sessions[n]; ok && cur.cmd == c {
			delete(m.sessions, n)
		}
		m.mu.Unlock()
	}(name, cmd)

	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if portOpen(port) {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}

	target, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, e error) {
		http.Error(w, "terminal proxy error: "+e.Error(), http.StatusBadGateway)
	}

	s := &session{
		name:  name,
		port:  port,
		cmd:   cmd,
		proxy: proxy,
		last:  time.Now(),
	}
	m.sessions[name] = s
	return s, nil
}

func buildLaunchScript(name, appCmd, shell string) string {
	if name == "ttyd" || name == "Terminal" || appCmd == "" {
		return fmt.Sprintf(`exec %s`, shell)
	}
	return fmt.Sprintf(`PKG=%q
CMD=%q
BIN="${CMD%%%% *}"
ARGS=""
if [ "$CMD" != "$BIN" ]; then ARGS="${CMD#* }"; fi

if command -v "$BIN" >/dev/null 2>&1; then
  eval "$CMD"
  echo
  echo "[DevDeck] Exited. Dropping to shell."
  exec %s
fi

if command -v pacman >/dev/null 2>&1 && pacman -Q "$PKG" >/dev/null 2>&1; then
  FOUND_BINS="$(pacman -Ql "$PKG" 2>/dev/null | awk '{print $2}' | grep -E '^/usr/(local/)?bin/.+' || true)"
  FIRST_BIN=""
  while IFS= read -r p; do
    if [ -n "$p" ] && [ -x "$p" ]; then FIRST_BIN="$p"; break; fi
  done <<< "$FOUND_BINS"

  if [ -n "$FIRST_BIN" ]; then
    COUNT="$(echo "$FOUND_BINS" | grep -c . || true)"
    if [ "$COUNT" -gt 1 ]; then
      printf '\033[1;36m[DevDeck]\033[0m %%s provides:\n' "$PKG"
      echo "$FOUND_BINS" | sed 's/^/  - /'
      printf '\nLaunching \033[1m%%s\033[0m ...\n\n' "$FIRST_BIN"
    fi
    if [ -n "$ARGS" ]; then
      eval '"$FIRST_BIN" '"$ARGS"
    else
      "$FIRST_BIN"
    fi
    echo
    echo "[DevDeck] Exited. Dropping to shell."
  else
    DESKTOP="$(pacman -Ql "$PKG" 2>/dev/null | awk '{print $2}' | grep -E '\.desktop$' || true)"
    printf '\033[1;33m[DevDeck]\033[0m %%s is installed, but has no /usr/bin CLI binary.\n' "$PKG"
    if [ -n "$DESKTOP" ]; then
      printf 'Detected desktop entry (GUI app — requires X11/Wayland/VNC):\n'
      echo "$DESKTOP" | sed 's/^/  - /'
    fi
    echo
  fi
  exec %s
fi

printf '\033[1;33m[DevDeck]\033[0m %%s is not installed yet.\n' "$PKG"
printf 'Click \033[1mRebuild\033[0m inside DevDeck to install \033[1m%%s\033[0m.\n\n' "$PKG"
exec %s`, name, appCmd, shell, shell, shell)
}

func freeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func portOpen(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 120*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}
