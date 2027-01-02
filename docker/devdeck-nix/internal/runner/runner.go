package runner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"devdeck/internal/store"
)

type LogHub struct {
	mu      sync.Mutex
	history []string
	subs    map[chan string]struct{}
}

func NewLogHub() *LogHub {
	return &LogHub{
		subs: map[chan string]struct{}{},
	}
}

func (h *LogHub) Append(line string) {
	entry := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line)
	h.mu.Lock()
	h.history = append(h.history, entry)
	if len(h.history) > 400 {
		h.history = h.history[len(h.history)-400:]
	}
	for ch := range h.subs {
		select {
		case ch <- entry:
		default:
		}
	}
	h.mu.Unlock()
}

func (h *LogHub) Snapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.history...)
}

func (h *LogHub) Subscribe() ([]string, chan string, func()) {
	ch := make(chan string, 64)
	h.mu.Lock()
	hist := append([]string(nil), h.history...)
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return hist, ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		close(ch)
		h.mu.Unlock()
	}
}

func (h *LogHub) Reset() {
	h.mu.Lock()
	h.history = nil
	h.mu.Unlock()
}

type Generation struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Active bool   `json:"active"`
}

// DetectNix returns true when the `nix` binary is available.
func DetectNix() bool {
	_, err := exec.LookPath("nix")
	return err == nil
}

type Runner interface {
	Rebuild() error
	Cancel() bool
	UpdateLock() error
	Start() error
	Stop() error
	Rollback(targetGen string) (string, error)
	CollectGarbage() error
	ListGenerations() []Generation
	IsMock() bool
}

// SelfRunner applies declarative flake.nix generations directly using single-user Nix.
type SelfRunner struct {
	store  *store.Store
	logs   *LogHub
	mu     sync.Mutex
	busy   bool
	cancel context.CancelFunc
}

func NewSelfRunner(s *store.Store, logs *LogHub) *SelfRunner {
	return &SelfRunner{store: s, logs: logs}
}

func (r *SelfRunner) IsMock() bool { return false }

func (r *SelfRunner) generationsDir() string {
	return filepath.Join(r.store.Dir(), "generations")
}

func (r *SelfRunner) profileLink() string {
	return filepath.Join(r.store.Dir(), "profile")
}

func (r *SelfRunner) ListGenerations() []Generation {
	dir := r.generationsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []Generation{}
	}
	activeTarget, _ := os.Readlink(r.profileLink())
	gens := []Generation{}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "gen-") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		gens = append(gens, Generation{
			Name:   e.Name(),
			Path:   full,
			Active: activeTarget == full || filepath.Base(activeTarget) == e.Name(),
		})
	}
	sort.Slice(gens, func(i, j int) bool { return gens[i].Name > gens[j].Name })
	return gens
}

func (r *SelfRunner) switchProfile(target string) error {
	tmp := r.profileLink() + ".tmp"
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, r.profileLink()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return r.store.SetActiveGeneration(filepath.Base(target))
}

func (r *SelfRunner) Rebuild() error {
	r.mu.Lock()
	if r.busy {
		r.mu.Unlock()
		return fmt.Errorf("a Nix build is already in progress")
	}
	r.busy = true
	r.mu.Unlock()

	detail, err := r.store.Get()
	if err != nil {
		r.mu.Lock()
		r.busy = false
		r.mu.Unlock()
		return err
	}
	_ = r.store.SetStatus("building", "", false)
	r.logs.Reset()
	r.logs.Append(fmt.Sprintf("Applying flake.nix (%d packages from %s)...", len(detail.Config.NixPackages), detail.Config.Channel))

	go func() {
		defer func() {
			r.mu.Lock()
			r.busy = false
			r.mu.Unlock()
		}()

		if err := os.MkdirAll(r.generationsDir(), 0o755); err != nil {
			r.logs.Append("ERROR: " + err.Error())
			_ = r.store.SetStatus("error", err.Error(), false)
			return
		}
		genName := fmt.Sprintf("gen-%s", time.Now().UTC().Format("20060102-150405"))
		outLink := filepath.Join(r.generationsDir(), genName)

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		r.mu.Lock()
		r.cancel = cancel
		r.mu.Unlock()
		defer func() {
			cancel()
			r.mu.Lock()
			r.cancel = nil
			r.mu.Unlock()
		}()

		dataDir := r.store.Dir()
		args := []string{
			"--extra-experimental-features", "nix-command flakes",
			"build",
			"-L",
			"--max-jobs", "1",
			"--cores", "2",
			"--out-link", outLink,
			"path:" + dataDir,
		}
		r.logs.Append("$ nix " + strings.Join(args, " "))
		if err := r.runStream(ctx, "nix", args...); err != nil {
			if ctx.Err() == context.Canceled {
				r.logs.Append("Build canceled by user.")
				_ = r.store.SetStatus("stopped", "Build canceled", false)
				return
			}
			r.logs.Append("ERROR: " + err.Error())
			_ = r.store.SetStatus("error", err.Error(), false)
			return
		}
		if err := r.switchProfile(outLink); err != nil {
			r.logs.Append("ERROR switching profile: " + err.Error())
			_ = r.store.SetStatus("error", err.Error(), false)
			return
		}
		r.logs.Append("Switched active profile -> " + genName)
		_ = r.store.SetStatus("running", "", true)
	}()
	return nil
}

func (r *SelfRunner) Cancel() bool {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (r *SelfRunner) UpdateLock() error {
	r.mu.Lock()
	if r.busy {
		r.mu.Unlock()
		return fmt.Errorf("another Nix operation is already in progress")
	}
	r.busy = true
	r.mu.Unlock()

	r.logs.Append("Updating flake.lock...")
	go func() {
		defer func() {
			r.mu.Lock()
			r.busy = false
			r.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		r.mu.Lock()
		r.cancel = cancel
		r.mu.Unlock()
		defer func() {
			cancel()
			r.mu.Lock()
			r.cancel = nil
			r.mu.Unlock()
		}()
		dataDir := r.store.Dir()
		args := []string{
			"--extra-experimental-features", "nix-command flakes",
			"flake", "update",
			"--flake", "path:" + dataDir,
		}
		r.logs.Append("$ nix " + strings.Join(args, " "))
		if err := r.runStream(ctx, "nix", args...); err != nil {
			r.logs.Append("UPDATE ERROR: " + err.Error())
			return
		}
		r.logs.Append("flake.lock updated. Click Rebuild to apply.")
	}()
	return nil
}

func (r *SelfRunner) Rollback(targetGen string) (string, error) {
	gens := r.ListGenerations()
	if len(gens) == 0 {
		return "", fmt.Errorf("no generations available yet")
	}
	var target Generation
	found := false
	if strings.TrimSpace(targetGen) != "" {
		for _, g := range gens {
			if g.Name == targetGen {
				target = g
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("generation %q not found", targetGen)
		}
	} else {
		if len(gens) < 2 {
			return "", fmt.Errorf("no previous generation to roll back to")
		}
		target = gens[1]
		for i, g := range gens {
			if g.Active && i+1 < len(gens) {
				target = gens[i+1]
				break
			}
		}
	}
	if err := r.switchProfile(target.Path); err != nil {
		return "", err
	}
	r.logs.Append("Switched active profile -> " + target.Name)
	_ = r.store.SetStatus("running", "", false)
	return target.Name, nil
}

func (r *SelfRunner) CollectGarbage() error {
	r.mu.Lock()
	if r.busy {
		r.mu.Unlock()
		return fmt.Errorf("another Nix operation is already in progress")
	}
	r.busy = true
	r.mu.Unlock()

	r.logs.Append("Running nix-collect-garbage --delete-older-than 7d...")
	go func() {
		defer func() {
			r.mu.Lock()
			r.busy = false
			r.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := r.runStream(ctx, "nix-collect-garbage", "--delete-older-than", "7d"); err != nil {
			r.logs.Append("GC ERROR: " + err.Error())
			return
		}
		r.logs.Append("Garbage collection complete.")
	}()
	return nil
}

func (r *SelfRunner) Start() error {
	return r.store.SetStatus("running", "", false)
}

func (r *SelfRunner) Stop() error {
	return r.store.SetStatus("stopped", "", false)
}

func (r *SelfRunner) runStream(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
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
	scan := func(rc io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(rc)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			r.logs.Append(sc.Text())
		}
	}
	wg.Add(2)
	go scan(stdout)
	go scan(stderr)
	wg.Wait()
	return cmd.Wait()
}

// MockRunner simulates Nix operations when `nix` is not installed (preview mode).
type MockRunner struct {
	store *store.Store
	logs  *LogHub
	mu    sync.Mutex
	gens  []Generation
}

func NewMockRunner(s *store.Store, logs *LogHub) *MockRunner {
	return &MockRunner{store: s, logs: logs}
}

func (m *MockRunner) IsMock() bool { return true }

func (m *MockRunner) Rebuild() error {
	detail, _ := m.store.Get()
	_ = m.store.SetStatus("building", "", false)
	m.logs.Reset()
	m.logs.Append(fmt.Sprintf("[preview] Would build flake.nix with %d packages...", len(detail.Config.NixPackages)))
	go func() {
		time.Sleep(400 * time.Millisecond)
		gen := fmt.Sprintf("gen-mock-%s", time.Now().UTC().Format("150405"))
		m.mu.Lock()
		for i := range m.gens {
			m.gens[i].Active = false
		}
		m.gens = append([]Generation{{Name: gen, Path: "/data/generations/" + gen, Active: true}}, m.gens...)
		m.mu.Unlock()
		_ = m.store.SetActiveGeneration(gen)
		m.logs.Append("[preview] Switched active profile -> " + gen)
		_ = m.store.SetStatus("running", "", true)
	}()
	return nil
}

func (m *MockRunner) Cancel() bool { return false }

func (m *MockRunner) UpdateLock() error {
	m.logs.Append("[preview] Would run nix flake update")
	return nil
}

func (m *MockRunner) Rollback(targetGen string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.gens) == 0 {
		return "", fmt.Errorf("no generations available yet")
	}
	idx := -1
	if strings.TrimSpace(targetGen) != "" {
		for i, g := range m.gens {
			if g.Name == targetGen {
				idx = i
				break
			}
		}
		if idx < 0 {
			return "", fmt.Errorf("generation %q not found", targetGen)
		}
	} else {
		if len(m.gens) < 2 {
			return "", fmt.Errorf("no previous generation to roll back to")
		}
		idx = 1
	}
	for i := range m.gens {
		m.gens[i].Active = i == idx
	}
	name := m.gens[idx].Name
	_ = m.store.SetActiveGeneration(name)
	m.logs.Append("[preview] Switched active profile -> " + name)
	return name, nil
}

func (m *MockRunner) CollectGarbage() error {
	m.logs.Append("[preview] Would run nix-collect-garbage --delete-older-than 7d")
	return nil
}

func (m *MockRunner) ListGenerations() []Generation {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Generation(nil), m.gens...)
}

func (m *MockRunner) Start() error { return m.store.SetStatus("running", "", false) }
func (m *MockRunner) Stop() error  { return m.store.SetStatus("stopped", "", false) }
