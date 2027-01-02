package agydaemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"devdeck/internal/runner"
	"devdeck/internal/store"
)

const DefaultInstanceName = "devdeck-nix-agy"

// Status describes the live state of the Antigravity CLI remote-control daemon.
type Status struct {
	State        string `json:"state"` // "active", "stopped", "not_signed_in", "missing"
	Enabled      bool   `json:"enabled"`
	InstanceName string `json:"instanceName"`
	ActiveName   string `json:"activeName,omitempty"`
	SignedIn     bool   `json:"signedIn"`
	Account      string `json:"account,omitempty"`
	Message      string `json:"message,omitempty"`
	LastError    string `json:"lastError,omitempty"`
	UpdatedAt    string `json:"updatedAt"`
}

// Supervisor manages the always-on `agy remote-control` daemon inside DevDeck.
type Supervisor struct {
	store *store.Store
	logs  *runner.LogHub

	mu        sync.Mutex
	lastError string
	started   bool
	cancel    context.CancelFunc
	wakeCh    chan struct{}
}

func New(s *store.Store, logs *runner.LogHub) *Supervisor {
	return &Supervisor{
		store:  s,
		logs:   logs,
		wakeCh: make(chan struct{}, 1),
	}
}

func (sup *Supervisor) logf(format string, args ...any) {
	msg := fmt.Sprintf("[agy-daemon] "+format, args...)
	log.Print(msg)
	if sup.logs != nil {
		sup.logs.Append(msg)
	}
}

// StartLoop starts the background reconciliation loop (idempotent).
func (sup *Supervisor) StartLoop() {
	sup.mu.Lock()
	if sup.started {
		sup.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	sup.cancel = cancel
	sup.started = true
	sup.mu.Unlock()

	go sup.loop(ctx)
}

// StopLoop stops the background reconciliation loop.
func (sup *Supervisor) StopLoop() {
	sup.mu.Lock()
	cancel := sup.cancel
	sup.started = false
	sup.cancel = nil
	sup.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Reconcile wakes the background loop to apply updated config immediately.
func (sup *Supervisor) Reconcile() {
	select {
	case sup.wakeCh <- struct{}{}:
	default:
	}
}

func (sup *Supervisor) loop(ctx context.Context) {
	sup.logf("supervisor started")
	for {
		delay := 30 * time.Second
		cfg := sup.currentConfig()
		if cfg.Enabled {
			if st := sup.reconcileOnce(ctx, cfg); st.State == "not_signed_in" || st.State == "missing" {
				delay = 15 * time.Second
			}
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-sup.wakeCh:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (sup *Supervisor) reconcileOnce(ctx context.Context, cfg store.AgyDaemonConfig) Status {
	name := sanitizeName(cfg.InstanceName)
	st := sup.Status(ctx)
	if st.State == "missing" || st.State == "not_signed_in" || st.State == "active" {
		return st
	}
	sup.logf("starting daemon as %q...", name)
	next, err := sup.Start(ctx, name)
	if err != nil {
		sup.logf("failed to start daemon: %v", err)
	}
	return next
}

func (sup *Supervisor) currentConfig() store.AgyDaemonConfig {
	detail, err := sup.store.Get()
	if err != nil {
		return store.AgyDaemonConfig{Enabled: false, InstanceName: DefaultInstanceName}
	}
	cfg := detail.Config.AgyDaemon
	cfg.InstanceName = sanitizeName(cfg.InstanceName)
	return cfg
}

func (sup *Supervisor) setLastError(msg string) {
	sup.mu.Lock()
	sup.lastError = msg
	sup.mu.Unlock()
}

func (sup *Supervisor) getLastError() string {
	sup.mu.Lock()
	defer sup.mu.Unlock()
	return sup.lastError
}

// Status probes `agy` live and returns the current daemon status.
func (sup *Supervisor) Status(ctx context.Context) Status {
	cfg := sup.currentConfig()
	now := time.Now().UTC().Format(time.RFC3339)
	st := Status{
		State:        "stopped",
		Enabled:      cfg.Enabled,
		InstanceName: cfg.InstanceName,
		LastError:    sup.getLastError(),
		UpdatedAt:    now,
	}

	agyBin := findAgyBinary()
	if agyBin == "" {
		st.State = "missing"
		st.Message = "agy binary not found in PATH or ~/.local/bin"
		return st
	}

	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	loginOut, loginErr := runCmd(probeCtx, agyBin, "login", "--status")
	if loginErr != nil {
		st.State = "not_signed_in"
		st.SignedIn = false
		st.Message = firstNonEmpty(strings.TrimSpace(loginOut), "Not signed in. Open Antigravity CLI and sign in first.")
		return st
	}
	st.SignedIn = true
	st.Account = parseLoginAccount(loginOut)

	statusOut, _ := runCmd(probeCtx, agyBin, "remote-control", "status")
	active, activeName, account := parseRemoteControlStatus(statusOut)
	if activeName != "" {
		st.ActiveName = activeName
	}
	if st.Account == "" && account != "" {
		st.Account = account
	}
	if active {
		st.State = "active"
		if st.ActiveName != "" {
			st.Message = fmt.Sprintf("Running as %s", st.ActiveName)
		} else {
			st.Message = "Daemon active"
		}
	} else {
		st.State = "stopped"
		st.Message = "Daemon stopped"
	}
	return st
}

// Start registers and starts the remote-control daemon with the given exact instance name.
func (sup *Supervisor) Start(ctx context.Context, name string) (Status, error) {
	cfg := sup.currentConfig()
	if strings.TrimSpace(name) == "" {
		name = cfg.InstanceName
	}
	name = sanitizeName(name)

	agyBin := findAgyBinary()
	if agyBin == "" {
		err := errors.New("agy binary not found in PATH or ~/.local/bin")
		sup.setLastError(err.Error())
		return sup.Status(ctx), err
	}

	loginCtx, cancelLogin := context.WithTimeout(ctx, 10*time.Second)
	loginOut, loginErr := runCmd(loginCtx, agyBin, "login", "--status")
	cancelLogin()
	if loginErr != nil {
		err := fmt.Errorf("not signed in to agy: %s", firstNonEmpty(strings.TrimSpace(loginOut), "run agy login first"))
		sup.setLastError(err.Error())
		return sup.Status(ctx), err
	}

	startCtx, cancelStart := context.WithTimeout(ctx, 30*time.Second)
	defer cancelStart()
	out, err := runCmd(startCtx, agyBin, "remote-control", "start", "--name", name)
	if err != nil {
		msg := firstNonEmpty(strings.TrimSpace(out), err.Error())
		sup.setLastError(msg)
		return sup.Status(ctx), fmt.Errorf("agy remote-control start failed: %s", msg)
	}
	sup.setLastError("")
	sup.logf("daemon started as %q", name)
	return sup.Status(ctx), nil
}

// Stop stops and unregisters the remote-control daemon.
func (sup *Supervisor) Stop(ctx context.Context) (Status, error) {
	agyBin := findAgyBinary()
	if agyBin == "" {
		err := errors.New("agy binary not found in PATH or ~/.local/bin")
		sup.setLastError(err.Error())
		return sup.Status(ctx), err
	}

	stopCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := runCmd(stopCtx, agyBin, "remote-control", "stop")
	if err != nil {
		msg := firstNonEmpty(strings.TrimSpace(out), err.Error())
		sup.setLastError(msg)
		return sup.Status(ctx), fmt.Errorf("agy remote-control stop failed: %s", msg)
	}
	sup.setLastError("")
	sup.logf("daemon stopped")
	return sup.Status(ctx), nil
}

// Restart stops the daemon (ignoring inactive errors) and starts it again with the exact name.
func (sup *Supervisor) Restart(ctx context.Context, name string) (Status, error) {
	agyBin := findAgyBinary()
	if agyBin == "" {
		err := errors.New("agy binary not found in PATH or ~/.local/bin")
		sup.setLastError(err.Error())
		return sup.Status(ctx), err
	}

	stopCtx, cancelStop := context.WithTimeout(ctx, 15*time.Second)
	_, _ = runCmd(stopCtx, agyBin, "remote-control", "stop")
	cancelStop()
	return sup.Start(ctx, name)
}

func sanitizeName(raw string) string {
	n := strings.TrimSpace(raw)
	if n == "" {
		return DefaultInstanceName
	}
	return n
}

func findAgyBinary() string {
	if p, err := exec.LookPath("agy"); err == nil {
		return p
	}
	home := strings.TrimSpace(os.Getenv("HOME"))
	if home == "" {
		home = "/home/coder"
	}
	candidate := filepath.Join(home, ".local", "bin", "agy")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return ""
}

func runCmd(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func parseRemoteControlStatus(out string) (active bool, instanceName, account string) {
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.Contains(lower, "status: active") {
			active = true
		}
		if strings.HasPrefix(lower, "instance name:") {
			val := strings.TrimSpace(trimmed[len("instance name:"):])
			if idx := strings.Index(val, " ("); idx >= 0 {
				val = strings.TrimSpace(val[:idx])
			}
			instanceName = val
		}
		if strings.HasPrefix(lower, "signed in as:") {
			account = strings.TrimSpace(trimmed[len("signed in as:"):])
		}
	}
	return active, instanceName, account
}

func parseLoginAccount(out string) string {
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "signed in as ") {
			val := strings.TrimSpace(trimmed[len("signed in as "):])
			if idx := strings.Index(val, " ("); idx >= 0 {
				val = strings.TrimSpace(val[:idx])
			}
			return strings.TrimSuffix(val, ".")
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
