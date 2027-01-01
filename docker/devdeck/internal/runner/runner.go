package runner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"devdeck/internal/store"
)

type LogHub struct {
	mu      sync.Mutex
	history map[string][]string
	subs    map[string]map[chan string]struct{}
}

func NewLogHub() *LogHub {
	return &LogHub{
		history: map[string][]string{},
		subs:    map[string]map[chan string]struct{}{},
	}
}

func (h *LogHub) Append(id, line string) {
	ts := time.Now().Format("15:04:05")
	entry := fmt.Sprintf("[%s] %s", ts, line)

	h.mu.Lock()
	h.history[id] = append(h.history[id], entry)
	if len(h.history[id]) > 400 {
		h.history[id] = h.history[id][len(h.history[id])-400:]
	}
	for ch := range h.subs[id] {
		select {
		case ch <- entry:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *LogHub) Subscribe(id string) ([]string, chan string, func()) {
	ch := make(chan string, 64)
	h.mu.Lock()
	hist := append([]string(nil), h.history[id]...)
	if h.subs[id] == nil {
		h.subs[id] = map[chan string]struct{}{}
	}
	h.subs[id][ch] = struct{}{}
	h.mu.Unlock()

	unsub := func() {
		h.mu.Lock()
		if m := h.subs[id]; m != nil {
			delete(m, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
	return hist, ch, unsub
}

func (h *LogHub) Reset(id string) {
	h.mu.Lock()
	h.history[id] = nil
	h.mu.Unlock()
}

type Runner interface {
	IsMock() bool
	Rebuild(id string) error
	Start(id string) error
	Stop(id string) error
	Remove(id string) error
}

func DetectDocker() bool {
	if _, err := os.Stat("/var/run/docker.sock"); err != nil {
		return false
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return false
	}
	return true
}

// MockRunner simulates Docker Compose lifecycle while operating on real files on disk.
type MockRunner struct {
	store *store.Store
	logs  *LogHub
}

func NewMockRunner(s *store.Store, logs *LogHub) *MockRunner {
	return &MockRunner{store: s, logs: logs}
}

func (m *MockRunner) IsMock() bool { return true }

func (m *MockRunner) Rebuild(id string) error {
	detail, err := m.store.GetWorkspace(id)
	if err != nil {
		return err
	}
	if err := m.store.SetStatus(id, "building", "", false); err != nil {
		return err
	}
	m.logs.Reset(id)
	m.logs.Append(id, fmt.Sprintf("[mock] Starting build for workspace %q (%s)", detail.Name, detail.Distro))

	go func() {
		lines := parseMockBuildSteps(detail.Files.Dockerfile, detail.ID, detail.Port, detail.SharedHome)
		for _, ln := range lines {
			time.Sleep(180 * time.Millisecond)
			m.logs.Append(id, ln)
		}
		if strings.TrimSpace(detail.Files.Dockerfile) == "" {
			_ = m.store.SetStatus(id, "error", "Dockerfile is empty", false)
			m.logs.Append(id, "[mock] ERROR: Dockerfile is empty")
			return
		}
		_ = m.store.SetStatus(id, "running", "", true)
		m.logs.Append(id, fmt.Sprintf("[mock] Workspace %q is now running on port %d", detail.Name, detail.Port))
	}()
	return nil
}

func (m *MockRunner) Start(id string) error {
	detail, err := m.store.GetWorkspace(id)
	if err != nil {
		return err
	}
	m.logs.Append(id, fmt.Sprintf("[mock] docker compose -p devdeck-%s up -d", id))
	m.logs.Append(id, fmt.Sprintf("[mock] Container devdeck-%s started (port %d)", id, detail.Port))
	return m.store.SetStatus(id, "running", "", false)
}

func (m *MockRunner) Stop(id string) error {
	m.logs.Append(id, fmt.Sprintf("[mock] docker compose -p devdeck-%s stop", id))
	m.logs.Append(id, fmt.Sprintf("[mock] Container devdeck-%s stopped", id))
	return m.store.SetStatus(id, "stopped", "", false)
}

func (m *MockRunner) Remove(id string) error {
	m.logs.Append(id, fmt.Sprintf("[mock] docker compose -p devdeck-%s down --remove-orphans", id))
	return nil
}

func parseMockBuildSteps(dockerfile, id string, port int, sharedHome bool) []string {
	out := []string{
		fmt.Sprintf("$ docker compose -p devdeck-%s up -d --build", id),
		"[+] Building 0.1s (mock engine)",
	}
	step := 1
	for _, raw := range strings.Split(dockerfile, "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		upper := strings.ToUpper(ln)
		if strings.HasPrefix(upper, "FROM ") ||
			strings.HasPrefix(upper, "RUN ") ||
			strings.HasPrefix(upper, "ENV ") ||
			strings.HasPrefix(upper, "WORKDIR ") ||
			strings.HasPrefix(upper, "COPY ") ||
			strings.HasPrefix(upper, "EXPOSE ") ||
			strings.HasPrefix(upper, "CMD ") {
			if len(ln) > 96 {
				ln = ln[:96] + "..."
			}
			out = append(out, fmt.Sprintf(" => [%d] %s", step, ln))
			step++
			if step > 10 {
				break
			}
		}
	}
	mountDesc := "isolated ./home"
	if sharedHome {
		mountDesc = "shared /Home/Dev"
	}
	out = append(out,
		fmt.Sprintf(" => exporting image devdeck/%s:latest", id),
		fmt.Sprintf(" ✔ Network devdeck-%s_default  Created", id),
		fmt.Sprintf(" ✔ Container devdeck-%s        Started (0.0.0.0:%d -> %d/tcp, %s)", id, port, port, mountDesc),
	)
	return out
}

// RealRunner shells out to `docker compose` against /var/run/docker.sock.
type RealRunner struct {
	store *store.Store
	logs  *LogHub
}

func NewRealRunner(s *store.Store, logs *LogHub) *RealRunner {
	return &RealRunner{store: s, logs: logs}
}

func (r *RealRunner) IsMock() bool { return false }

func (r *RealRunner) Rebuild(id string) error {
	if _, err := r.store.GetWorkspace(id); err != nil {
		return err
	}
	if err := r.store.SetStatus(id, "building", "", false); err != nil {
		return err
	}
	r.logs.Reset(id)
	go func() {
		err := r.runCompose(context.Background(), id, "up", "-d", "--build", "--remove-orphans")
		if err != nil {
			_ = r.store.SetStatus(id, "error", err.Error(), false)
			r.logs.Append(id, "ERROR: "+err.Error())
			return
		}
		_ = r.store.SetStatus(id, "running", "", true)
		r.logs.Append(id, "Build & start complete.")
	}()
	return nil
}

func (r *RealRunner) Start(id string) error {
	if err := r.runCompose(context.Background(), id, "up", "-d"); err != nil {
		_ = r.store.SetStatus(id, "error", err.Error(), false)
		return err
	}
	return r.store.SetStatus(id, "running", "", false)
}

func (r *RealRunner) Stop(id string) error {
	if err := r.runCompose(context.Background(), id, "stop"); err != nil {
		return err
	}
	return r.store.SetStatus(id, "stopped", "", false)
}

func (r *RealRunner) Remove(id string) error {
	return r.runCompose(context.Background(), id, "down", "--remove-orphans")
}

func (r *RealRunner) runCompose(ctx context.Context, id string, args ...string) error {
	dir := r.store.WorkspaceDir(id)
	composeFile := filepath.Join(dir, "compose.yaml")
	cmdArgs := append([]string{"compose", "-p", "devdeck-" + id, "-f", composeFile}, args...)
	r.logs.Append(id, "$ docker "+strings.Join(cmdArgs, " "))

	cmd := exec.CommandContext(ctx, "docker", cmdArgs...)
	cmd.Dir = dir
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var wg sync.WaitGroup
	stream := func(rc io.ReadCloser) {
		defer wg.Done()
		sc := bufio.NewScanner(rc)
		for sc.Scan() {
			r.logs.Append(id, sc.Text())
		}
	}
	wg.Add(2)
	go stream(stdout)
	go stream(stderr)
	wg.Wait()
	return cmd.Wait()
}
