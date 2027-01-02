package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type EnvVar struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// AppOptions holds optional per-app launch flags and environment overrides.
type AppOptions struct {
	DangerouslySkipPermissions bool     `json:"dangerouslySkipPermissions,omitempty"`
	RemoteControl              bool     `json:"remoteControl,omitempty"`
	ToolPermission             string   `json:"toolPermission,omitempty"`          // "", "request-review", "proceed-in-sandbox", "always-proceed", "strict"
	AllowNonWorkspaceAccess    string   `json:"allowNonWorkspaceAccess,omitempty"` // "", "true", "false"
	ArtifactReviewPolicy       string   `json:"artifactReviewPolicy,omitempty"`    // "", "asks-for-review", "always-proceed"
	ExtraArgs                  string   `json:"extraArgs,omitempty"`
	EnvVars                    []EnvVar `json:"envVars,omitempty"`
}

// AppMeta defines how an installed Arch app launches from the Home desktop.
type AppMeta struct {
	Label   string      `json:"label,omitempty"` // optional display name on Home (e.g. "Terminal")
	Mode    string      `json:"mode"`            // "terminal" (default), "gui", or "web"
	Cmd     string      `json:"cmd"`             // command to run inside container (e.g. "nvim", "agy")
	Port    int         `json:"port"`            // optional web port exposed by Dockerfile & compose.yaml
	Pinned  *bool       `json:"pinned"`          // nil = use default (hide plumbing, show apps)
	Options *AppOptions `json:"options,omitempty"`
}

var defaultAppCmds = map[string]string{
	"antigravity-cli": "agy",
	"neovim":          "nvim",
	"ripgrep":         "rg",
	"github-cli":      "gh",
	"openssh":         "ssh",
	"base-devel":      "gcc --version",
	"lazygit-git":     "lazygit",
	"yay-bin":         "yay",
}

// IsAgyApp returns true if the package name or resolved command refers to Antigravity CLI (agy).
func IsAgyApp(name string, meta AppMeta) bool {
	if strings.EqualFold(name, "antigravity-cli") {
		return true
	}
	fields := strings.Fields(strings.TrimSpace(meta.Cmd))
	if len(fields) == 0 {
		return false
	}
	base := filepath.Base(fields[0])
	return base == "agy"
}

// ResolveLaunch computes the effective launch command and per-app env overrides for an app.
// Session-only flags (e.g. agy --settings '{...}') never mutate ~/.gemini/antigravity-cli/settings.json.
func ResolveLaunch(name string, meta AppMeta) (string, []string) {
	cmd := strings.TrimSpace(meta.Cmd)
	if cmd == "" || (name == "antigravity-cli" && cmd == "antigravity-cli") {
		if def, ok := defaultAppCmds[name]; ok {
			cmd = def
		} else {
			cmd = name
		}
	}

	var extra []string
	if opts := meta.Options; opts != nil {
		if IsAgyApp(name, meta) {
			if opts.DangerouslySkipPermissions && !strings.Contains(cmd, "--dangerously-skip-permissions") {
				extra = append(extra, "--dangerously-skip-permissions")
			}
			if opts.RemoteControl && !strings.Contains(cmd, "--remote-control") {
				extra = append(extra, "--remote-control")
			}
			settings := map[string]any{}
			switch opts.ToolPermission {
			case "request-review", "proceed-in-sandbox", "always-proceed", "strict":
				settings["toolPermission"] = opts.ToolPermission
			}
			switch opts.AllowNonWorkspaceAccess {
			case "true":
				settings["allowNonWorkspaceAccess"] = true
			case "false":
				settings["allowNonWorkspaceAccess"] = false
			}
			switch opts.ArtifactReviewPolicy {
			case "asks-for-review", "always-proceed":
				settings["artifactReviewPolicy"] = opts.ArtifactReviewPolicy
			}
			if len(settings) > 0 && !strings.Contains(cmd, "--settings") {
				if raw, err := json.Marshal(settings); err == nil {
					quoted := "'" + strings.ReplaceAll(string(raw), "'", `'\''`) + "'"
					extra = append(extra, "--settings", quoted)
				}
			}
		}
		if args := strings.TrimSpace(opts.ExtraArgs); args != "" {
			extra = append(extra, args)
		}
	}

	if len(extra) > 0 {
		cmd = strings.TrimSpace(cmd + " " + strings.Join(extra, " "))
	}

	var env []string
	if meta.Options != nil {
		for _, ev := range meta.Options.EnvVars {
			k := strings.TrimSpace(ev.Key)
			if k == "" || strings.ContainsAny(k, "= \t\r\n") {
				continue
			}
			env = append(env, k+"="+ev.Value)
		}
	}
	return cmd, env
}

// MergeEnv returns base environment with overrides applied (replacing matching keys).
func MergeEnv(base, overrides []string) []string {
	if len(overrides) == 0 {
		return base
	}
	overrideKeys := make(map[string]bool, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			overrideKeys[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		if k, _, ok := strings.Cut(kv, "="); ok && overrideKeys[k] {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, overrides...)
	return out
}

// AgyDaemonConfig controls the built-in always-on `agy remote-control` daemon supervisor.
type AgyDaemonConfig struct {
	Enabled      bool   `json:"enabled"`
	InstanceName string `json:"instanceName,omitempty"`
}

// ArchConfig holds every declarative Dockerfile + Compose setting for the single Arch system.
type ArchConfig struct {
	Name           string             `json:"name"`
	BaseImage      string             `json:"baseImage"`
	Port           int                `json:"port"`
	SharedHome     bool               `json:"sharedHome"`
	Username       string             `json:"username"`
	UID            int                `json:"uid"`
	GID            int                `json:"gid"`
	Passwordless   bool               `json:"passwordlessSudo"`
	Shell          string             `json:"shell"`
	Workdir        string             `json:"workdir"`
	Locale         string             `json:"locale"`
	Timezone       string             `json:"timezone"`
	EnableTTYD     bool               `json:"enableTtyd"`
	TTYDTitle      string             `json:"ttydTitle"`
	CleanCache     bool               `json:"cleanCache"`
	UseChaoticAUR  bool               `json:"useChaoticAur"`
	PacmanPackages []string           `json:"pacmanPackages"`
	AURPackages    []string           `json:"aurPackages"`
	EnvVars        []EnvVar           `json:"envVars"`
	AppMeta        map[string]AppMeta `json:"appMeta"`
	AgyDaemon      AgyDaemonConfig    `json:"agyDaemon"`
	CustomRun      string             `json:"customRun"`
}

func DefaultConfig() ArchConfig {
	return ArchConfig{
		Name:           "Arch Dev",
		BaseImage:      "archlinux:latest",
		Port:           7690,
		SharedHome:     true,
		Username:       "coder",
		UID:            1000,
		GID:            1000,
		Passwordless:   true,
		Shell:          "/bin/bash",
		Workdir:        "/home/coder",
		Locale:         "C.UTF-8",
		Timezone:       "UTC",
		EnableTTYD:     true,
		TTYDTitle:      "DevDeck",
		CleanCache:     true,
		UseChaoticAUR:  true,
		PacmanPackages: []string{"base-devel", "git", "curl", "tmux", "neovim", "ripgrep", "fd", "jq", "unzip", "openssh", "ttyd"},
		AURPackages:    []string{},
		EnvVars:        []EnvVar{{Key: "TERM", Value: "xterm-256color"}},
		AppMeta: map[string]AppMeta{
			"ttyd":       {Label: "Terminal", Mode: "web", Cmd: "ttyd", Port: 7701, Pinned: boolPtr(true)},
			"neovim":     {Label: "Neovim", Mode: "terminal", Cmd: "nvim", Pinned: boolPtr(true)},
			"tmux":       {Label: "Tmux", Mode: "terminal", Cmd: "tmux", Pinned: boolPtr(true)},
			"base-devel": {Mode: "terminal", Cmd: "gcc --version", Pinned: boolPtr(false)},
			"git":        {Mode: "terminal", Cmd: "git", Pinned: boolPtr(false)},
			"curl":       {Mode: "terminal", Cmd: "curl", Pinned: boolPtr(false)},
			"ripgrep":    {Mode: "terminal", Cmd: "rg --help", Pinned: boolPtr(false)},
			"fd":         {Mode: "terminal", Cmd: "fd", Pinned: boolPtr(false)},
			"jq":         {Mode: "terminal", Cmd: "jq", Pinned: boolPtr(false)},
			"unzip":      {Mode: "terminal", Cmd: "unzip", Pinned: boolPtr(false)},
			"openssh":    {Mode: "terminal", Cmd: "ssh", Pinned: boolPtr(false)},
		},
		AgyDaemon: AgyDaemonConfig{Enabled: false, InstanceName: "devdeck-agy"},
		CustomRun: "",
	}
}

type Files struct {
	Dockerfile string `json:"dockerfile"`
	Compose    string `json:"compose"`
	Env        string `json:"env"`
}

type System struct {
	Status      string     `json:"status"` // running, building, stopped, error
	Dirty       bool       `json:"dirty"`  // true when config changed since last rebuild
	Config      ArchConfig `json:"config"`
	UpdatedAt   string     `json:"updatedAt"`
	LastBuildAt string     `json:"lastBuildAt,omitempty"`
	LastError   string     `json:"lastError,omitempty"`
}

type SystemDetail struct {
	System
	Files Files `json:"files"`
}

type Store struct {
	mu  sync.RWMutex
	dir string
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dataDir}
	if _, err := os.Stat(filepath.Join(dataDir, "system.json")); errors.Is(err, os.ErrNotExist) {
		now := time.Now().UTC().Format(time.RFC3339)
		sys := System{
			Status:    "stopped",
			Dirty:     false,
			Config:    DefaultConfig(),
			UpdatedAt: now,
		}
		if err := s.writeLocked(sys, RenderFiles(sys.Config)); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func RenderFiles(c ArchConfig) Files {
	c = NormalizeConfig(c)
	return Files{
		Dockerfile: RenderDockerfile(c),
		Compose:    RenderCompose(c),
		Env:        RenderEnv(c),
	}
}

func RenderDockerfile(c ArchConfig) string {
	c = NormalizeConfig(c)

	pac := append([]string(nil), c.PacmanPackages...)
	if c.EnableTTYD && !contains(pac, "ttyd") {
		pac = append(pac, "ttyd")
	}
	if len(c.AURPackages) > 0 {
		for _, req := range []string{"base-devel", "git"} {
			if !contains(pac, req) {
				pac = append([]string{req}, pac...)
			}
		}
	}
	switch c.Shell {
	case "/bin/zsh":
		if !contains(pac, "zsh") {
			pac = append(pac, "zsh")
		}
	case "/usr/bin/fish":
		if !contains(pac, "fish") {
			pac = append(pac, "fish")
		}
	}

	var b strings.Builder
	b.WriteString("FROM golang:1.23-alpine AS build\n")
	b.WriteString("WORKDIR /src\n")
	b.WriteString("COPY go.mod ./\n")
	b.WriteString("COPY . .\n")
	b.WriteString("RUN CGO_ENABLED=0 GOOS=linux go build -o /out/devdeck .\n\n")
	fmt.Fprintf(&b, "FROM %s\n\n", c.BaseImage)

	homeDir := "/home/" + c.Username
	envs := []string{
		fmt.Sprintf("HOME=%s", homeDir),
		fmt.Sprintf("LANG=%s", c.Locale),
		fmt.Sprintf("TZ=%s", c.Timezone),
	}
	for _, ev := range c.EnvVars {
		k := strings.TrimSpace(ev.Key)
		if k == "" || k == "HOME" || k == "LANG" || k == "TZ" {
			continue
		}
		envs = append(envs, fmt.Sprintf("%s=%s", k, ev.Value))
	}
	b.WriteString("ENV " + strings.Join(envs, " \\\n    ") + "\n\n")

	b.WriteString("RUN ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone && \\\n")
	b.WriteString("    pacman -Syu --noconfirm")
	if len(pac) > 0 {
		b.WriteString(" && \\\n    pacman -S --noconfirm --needed \\\n")
		for _, p := range pac {
			fmt.Fprintf(&b, "      %s \\\n", p)
		}
	}
	if c.CleanCache {
		b.WriteString("    && pacman -Scc --noconfirm && \\\n    ")
	} else {
		b.WriteString("    && \\\n    ")
	}
	fmt.Fprintf(&b, "groupadd -g %d %s && \\\n", c.GID, c.Username)
	fmt.Fprintf(&b, "    useradd -m -u %d -g %d -s %s %s", c.UID, c.GID, c.Shell, c.Username)
	if c.Passwordless {
		fmt.Fprintf(&b, " && \\\n    echo \"%s ALL=(ALL) NOPASSWD: ALL\" > /etc/sudoers.d/%s", c.Username, c.Username)
	}
	b.WriteString("\n\n")

	df := strings.ReplaceAll(b.String(), "\\\n    && ", "&& ")
	b.Reset()
	b.WriteString(df)

	fmt.Fprintf(&b, "USER %d:%d\n", c.UID, c.GID)
	fmt.Fprintf(&b, "WORKDIR %s\n\n", c.Workdir)

	if len(c.AURPackages) > 0 {
		if c.UseChaoticAUR {
			b.WriteString("# Enable Chaotic-AUR for prebuilt AUR binaries (falls back to yay-bin)\n")
			b.WriteString("RUN sudo pacman-key --init && \\\n")
			b.WriteString("    sudo pacman-key --recv-key 3056513887B78AEB --keyserver keyserver.ubuntu.com && \\\n")
			b.WriteString("    sudo pacman-key --lsign-key 3056513887B78AEB && \\\n")
			b.WriteString("    sudo pacman -U --noconfirm 'https://cdn-mirror.chaotic.cx/chaotic-aur/chaotic-keyring.pkg.tar.zst' 'https://cdn-mirror.chaotic.cx/chaotic-aur/chaotic-mirrorlist.pkg.tar.zst' && \\\n")
			b.WriteString("    printf '\\n[chaotic-aur]\\nInclude = /etc/pacman.d/chaotic-mirrorlist\\n' | sudo tee -a /etc/pacman.conf >/dev/null && \\\n")
			b.WriteString("    sudo pacman -Sy --noconfirm\n\n")
		}
		b.WriteString("# Bootstrap yay-bin and install AUR packages (prebuilt from Chaotic-AUR first)\n")
		b.WriteString("RUN git clone --depth 1 https://aur.archlinux.org/yay-bin.git /tmp/yay-bin && \\\n")
		b.WriteString("    cd /tmp/yay-bin && makepkg -si --noconfirm && \\\n")
		b.WriteString("    rm -rf /tmp/yay-bin && \\\n")
		fmt.Fprintf(&b, "    yay -S --noconfirm --needed %s", strings.Join(c.AURPackages, " "))
		if c.CleanCache {
			b.WriteString(" && \\\n    yay -Scc --noconfirm")
		}
		b.WriteString("\n\n")
	}

	if strings.TrimSpace(c.CustomRun) != "" {
		b.WriteString("# Custom commands\n")
		for _, ln := range strings.Split(strings.TrimSpace(c.CustomRun), "\n") {
			t := strings.TrimSpace(ln)
			if t == "" {
				continue
			}
			if strings.HasPrefix(strings.ToUpper(t), "RUN ") {
				b.WriteString(t + "\n")
			} else {
				b.WriteString("RUN " + t + "\n")
			}
		}
		b.WriteString("\n")
	}

	if c.EnableTTYD {
		ports := collectExposedPorts(c)
		for _, p := range ports {
			fmt.Fprintf(&b, "EXPOSE %d\n", p)
		}
		b.WriteString("\n")
	} else {
		ports := collectExtraWebPorts(c)
		for _, p := range ports {
			fmt.Fprintf(&b, "EXPOSE %d\n", p)
		}
		if len(ports) > 0 {
			b.WriteString("\n")
		}
	}
	b.WriteString("COPY --from=build /out/devdeck /usr/local/bin/devdeck\n\n")
	b.WriteString("CMD [\"devdeck\"]\n")
	return b.String()
}

func collectExtraWebPorts(c ArchConfig) []int {
	seen := map[int]bool{c.Port: true}
	out := []int{}
	for _, m := range c.AppMeta {
		if m.Mode == "web" && m.Port > 0 && !seen[m.Port] {
			seen[m.Port] = true
			out = append(out, m.Port)
		}
	}
	sort.Ints(out)
	return out
}

func collectExposedPorts(c ArchConfig) []int {
	out := []int{c.Port}
	out = append(out, collectExtraWebPorts(c)...)
	return out
}

func RenderCompose(c ArchConfig) string {
	c = NormalizeConfig(c)
	homeDir := "/home/" + c.Username
	mount := fmt.Sprintf("      - ./home:%s", homeDir)
	if c.SharedHome {
		mount = fmt.Sprintf("      - ${SHARED_DEV_HOME:-/home/coder}:%s", homeDir)
	}
	var b strings.Builder
	b.WriteString("services:\n")
	b.WriteString("  devdeck:\n")
	b.WriteString("    build:\n")
	b.WriteString("      context: .\n")
	b.WriteString("      dockerfile: Dockerfile\n")
	b.WriteString("    container_name: devdeck\n")
	b.WriteString("    restart: unless-stopped\n")
	b.WriteString("    ports:\n")
	for _, p := range collectExposedPorts(c) {
		fmt.Fprintf(&b, "      - \"%d:%d\"\n", p, p)
	}
	b.WriteString("    environment:\n")
	fmt.Fprintf(&b, "      - PORT=%d\n", c.Port)
	b.WriteString("      - DATA_DIR=/data\n")
	fmt.Fprintf(&b, "      - HOME=%s\n", homeDir)
	fmt.Fprintf(&b, "      - TZ=%s\n", c.Timezone)
	b.WriteString("    volumes:\n")
	b.WriteString("      - ./data:/data\n")
	b.WriteString(mount + "\n")
	return b.String()
}

func RenderEnv(c ArchConfig) string {
	c = NormalizeConfig(c)
	var b strings.Builder
	fmt.Fprintf(&b, "PORT=%d\n", c.Port)
	b.WriteString("SHARED_DEV_HOME=/home/coder\n")
	for _, ev := range c.EnvVars {
		if strings.TrimSpace(ev.Key) == "" {
			continue
		}
		fmt.Fprintf(&b, "%s=%s\n", ev.Key, ev.Value)
	}
	return b.String()
}

func NormalizeConfig(c ArchConfig) ArchConfig {
	def := DefaultConfig()
	if strings.TrimSpace(c.Name) == "" {
		c.Name = def.Name
	}
	if strings.TrimSpace(c.BaseImage) == "" {
		c.BaseImage = def.BaseImage
	}
	if c.Port <= 0 {
		c.Port = def.Port
	}
	if strings.TrimSpace(c.Username) == "" {
		c.Username = def.Username
	}
	if c.UID <= 0 {
		c.UID = def.UID
	}
	if c.GID <= 0 {
		c.GID = def.GID
	}
	if strings.TrimSpace(c.Shell) == "" {
		c.Shell = def.Shell
	}
	if strings.TrimSpace(c.Workdir) == "" {
		c.Workdir = "/home/" + c.Username
	}
	if strings.TrimSpace(c.Locale) == "" {
		c.Locale = def.Locale
	}
	if strings.TrimSpace(c.Timezone) == "" {
		c.Timezone = def.Timezone
	}
	if c.PacmanPackages == nil {
		c.PacmanPackages = def.PacmanPackages
	}
	if c.AURPackages == nil {
		c.AURPackages = []string{}
	}
	if c.EnvVars == nil {
		c.EnvVars = def.EnvVars
	}
	if c.AppMeta == nil {
		c.AppMeta = map[string]AppMeta{}
	}
	if strings.TrimSpace(c.AgyDaemon.InstanceName) == "" {
		c.AgyDaemon.InstanceName = "devdeck-agy"
	}
	return c
}

func (s *Store) Get() (SystemDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sys, err := s.readMetaLocked()
	if err != nil {
		return SystemDetail{}, err
	}
	sys.Config = NormalizeConfig(sys.Config)
	return SystemDetail{System: sys, Files: s.readFilesLocked()}, nil
}

func (s *Store) Save(cfg ArchConfig, manualFiles *Files) (SystemDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sys, err := s.readMetaLocked()
	if err != nil {
		return SystemDetail{}, err
	}
	sys.Config = NormalizeConfig(cfg)
	sys.Dirty = true
	sys.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	files := RenderFiles(sys.Config)
	if manualFiles != nil {
		files = *manualFiles
	}
	if err := s.writeLocked(sys, files); err != nil {
		return SystemDetail{}, err
	}
	return SystemDetail{System: sys, Files: files}, nil
}

func (s *Store) SetStatus(status, lastError string, built bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sys, err := s.readMetaLocked()
	if err != nil {
		return err
	}
	sys.Status = status
	sys.LastError = lastError
	sys.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if built {
		sys.LastBuildAt = sys.UpdatedAt
		sys.Dirty = false
	}
	b, err := json.MarshalIndent(sys, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, "system.json"), append(b, '\n'), 0o644)
}

func (s *Store) readMetaLocked() (System, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, "system.json"))
	if err != nil {
		return System{}, err
	}
	var sys System
	if err := json.Unmarshal(b, &sys); err != nil {
		return System{}, err
	}
	return sys, nil
}

func (s *Store) readFilesLocked() Files {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(s.dir, name))
		if err != nil {
			return ""
		}
		return string(b)
	}
	return Files{
		Dockerfile: read("Dockerfile"),
		Compose:    read("compose.yaml"),
		Env:        read(".env"),
	}
}

func (s *Store) writeLocked(sys System, f Files) error {
	b, err := json.MarshalIndent(sys, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "system.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "Dockerfile"), []byte(f.Dockerfile), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "compose.yaml"), []byte(f.Compose), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, ".env"), []byte(f.Env), 0o644); err != nil {
		return err
	}
	return nil
}

func boolPtr(v bool) *bool { return &v }

func contains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
