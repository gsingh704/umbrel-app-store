package runner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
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

// DetectArch returns true when running directly inside a self-contained Arch Linux host/container.
func DetectArch() bool {
	_, err := exec.LookPath("pacman")
	return err == nil
}

type Runner interface {
	IsMock() bool
	Rebuild() error
	Start() error
	Stop() error
}

// SelfRunner applies DevDeck's declarative Dockerfile packages directly inside
// the Arch Linux container using pacman and yay — zero docker.sock needed.
type SelfRunner struct {
	store *store.Store
	logs  *LogHub
}

func NewSelfRunner(s *store.Store, logs *LogHub) *SelfRunner {
	return &SelfRunner{store: s, logs: logs}
}

func (r *SelfRunner) IsMock() bool { return false }

func (r *SelfRunner) Rebuild() error {
	detail, err := r.store.Get()
	if err != nil {
		return err
	}
	if err := r.store.SetStatus("building", "", false); err != nil {
		return err
	}
	r.logs.Reset()
	go func() {
		ctx := context.Background()
		c := detail.Config

		r.logs.Append("Syncing Arch packages declared in DevDeck's Dockerfile...")
		pacArgs := append([]string{"pacman", "-Syu", "--noconfirm", "--needed"}, c.PacmanPackages...)
		if err := r.runStream(ctx, "sudo", pacArgs...); err != nil {
			_ = r.store.SetStatus("error", err.Error(), false)
			r.logs.Append("ERROR: " + err.Error())
			return
		}

		if len(c.AURPackages) > 0 {
			remaining := []string{}
			if c.UseChaoticAUR {
				r.ensureChaoticAUR(ctx)
				prebuilt := []string{}
				for _, pkg := range c.AURPackages {
					if exec.CommandContext(ctx, "pacman", "-Si", pkg).Run() == nil {
						prebuilt = append(prebuilt, pkg)
					} else {
						remaining = append(remaining, pkg)
					}
				}
				if len(prebuilt) > 0 {
					r.logs.Append("Installing prebuilt binaries from Chaotic-AUR: " + strings.Join(prebuilt, ", "))
					args := append([]string{"pacman", "-S", "--noconfirm", "--needed"}, prebuilt...)
					if err := r.runStream(ctx, "sudo", args...); err != nil {
						r.logs.Append("Chaotic-AUR install failed, falling back to yay: " + err.Error())
						remaining = append(remaining, prebuilt...)
					}
				}
			} else {
				remaining = c.AURPackages
			}

			if len(remaining) > 0 {
				if _, err := exec.LookPath("yay"); err != nil {
					r.logs.Append("Bootstrapping yay-bin for AUR packages...")
					boot := "git clone --depth 1 https://aur.archlinux.org/yay-bin.git /tmp/yay-bin && cd /tmp/yay-bin && makepkg -si --noconfirm && rm -rf /tmp/yay-bin"
					if err := r.runStream(ctx, "bash", "-c", boot); err != nil {
						_ = r.store.SetStatus("error", err.Error(), false)
						r.logs.Append("ERROR: " + err.Error())
						return
					}
				}
				aurArgs := append([]string{"-S", "--noconfirm", "--needed"}, remaining...)
				if err := r.runStream(ctx, "yay", aurArgs...); err != nil {
					_ = r.store.SetStatus("error", err.Error(), false)
					r.logs.Append("ERROR: " + err.Error())
					return
				}
			}
		}

		if c.CleanCache {
			_ = r.runStream(ctx, "sudo", "pacman", "-Scc", "--noconfirm")
		}

		_ = r.store.SetStatus("running", "", true)
		r.logs.Append("Self-contained Arch sync complete.")
	}()
	return nil
}

func (r *SelfRunner) Start() error {
	r.logs.Append("DevDeck is already running in self-contained mode.")
	return r.store.SetStatus("running", "", false)
}

func (r *SelfRunner) Stop() error {
	r.logs.Append("DevDeck stays running in self-contained mode.")
	return r.store.SetStatus("running", "", false)
}

func (r *SelfRunner) ensureChaoticAUR(ctx context.Context) {
	check := exec.CommandContext(ctx, "grep", "-q", `^\[chaotic-aur\]`, "/etc/pacman.conf")
	if check.Run() == nil {
		return
	}
	r.logs.Append("Enabling Chaotic-AUR for prebuilt AUR binaries...")
	setup := `sudo pacman-key --init && sudo pacman-key --recv-key 3056513887B78AEB --keyserver keyserver.ubuntu.com && sudo pacman-key --lsign-key 3056513887B78AEB && sudo pacman -U --noconfirm 'https://cdn-mirror.chaotic.cx/chaotic-aur/chaotic-keyring.pkg.tar.zst' 'https://cdn-mirror.chaotic.cx/chaotic-aur/chaotic-mirrorlist.pkg.tar.zst' && printf '\n[chaotic-aur]\nInclude = /etc/pacman.d/chaotic-mirrorlist\n' | sudo tee -a /etc/pacman.conf >/dev/null && sudo pacman -Sy --noconfirm`
	if err := r.runStream(ctx, "bash", "-c", setup); err != nil {
		r.logs.Append("Chaotic-AUR setup skipped (falling back to yay): " + err.Error())
	}
}

func (r *SelfRunner) runStream(ctx context.Context, name string, args ...string) error {
	r.logs.Append("$ " + name + " " + strings.Join(args, " "))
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
	stream := func(rc io.ReadCloser) {
		defer wg.Done()
		sc := bufio.NewScanner(rc)
		for sc.Scan() {
			r.logs.Append(sc.Text())
		}
	}
	wg.Add(2)
	go stream(stdout)
	go stream(stderr)
	wg.Wait()
	return cmd.Wait()
}

// MockRunner is used when previewing DevDeck outside Arch Linux (e.g. inside Debian code-server).
type MockRunner struct {
	store *store.Store
	logs  *LogHub
}

func NewMockRunner(s *store.Store, logs *LogHub) *MockRunner {
	return &MockRunner{store: s, logs: logs}
}

func (m *MockRunner) IsMock() bool { return true }

func (m *MockRunner) Rebuild() error {
	detail, err := m.store.Get()
	if err != nil {
		return err
	}
	if err := m.store.SetStatus("building", "", false); err != nil {
		return err
	}
	m.logs.Reset()
	m.logs.Append("[preview] Not running on Arch Linux — simulating self-contained package sync")
	go func() {
		steps := []string{
			fmt.Sprintf("$ sudo pacman -Syu --noconfirm --needed %s", strings.Join(detail.Config.PacmanPackages, " ")),
		}
		if len(detail.Config.AURPackages) > 0 {
			steps = append(steps, fmt.Sprintf("$ yay -S --noconfirm --needed %s", strings.Join(detail.Config.AURPackages, " ")))
		}
		if detail.Config.CleanCache {
			steps = append(steps, "$ sudo pacman -Scc --noconfirm")
		}
		steps = append(steps, "[preview] Saved declarative Dockerfile for DevDeck itself.")
		for _, s := range steps {
			time.Sleep(180 * time.Millisecond)
			m.logs.Append(s)
		}
		_ = m.store.SetStatus("running", "", true)
	}()
	return nil
}

func (m *MockRunner) Start() error {
	m.logs.Append("[preview] DevDeck marked running.")
	return m.store.SetStatus("running", "", false)
}

func (m *MockRunner) Stop() error {
	m.logs.Append("[preview] DevDeck marked stopped.")
	return m.store.SetStatus("stopped", "", false)
}
