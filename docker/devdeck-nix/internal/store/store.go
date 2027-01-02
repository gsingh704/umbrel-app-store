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

// AppMeta defines how an installed Nix app launches from the Home desktop.
type AppMeta struct {
	Label   string      `json:"label,omitempty"`
	Mode    string      `json:"mode"` // "terminal" (default), "gui", or "web"
	Cmd     string      `json:"cmd"`
	Port    int         `json:"port"`
	Pinned  *bool       `json:"pinned"`
	Options *AppOptions `json:"options,omitempty"`
}

var defaultAppCmds = map[string]string{
	"antigravity-cli": "agy",
	"code-server":     "code-server --bind-addr 127.0.0.1:8080 --auth none --disable-telemetry --disable-update-check /home/coder",
	"opencode":        "opencode web --hostname 127.0.0.1 --port 4096",
	"filebrowser":     "filebrowser -a 127.0.0.1 -p 8082 -b /web/filebrowser -r /home/coder --noauth",
	"dufs":            "dufs -b 127.0.0.1 -p 8083 --path-prefix /web/dufs -A /home/coder",
	"miniserve":       "miniserve --interfaces 127.0.0.1 --port 8084 --upload-files /home/coder",
	"jupyter":         "jupyter lab --ip=127.0.0.1 --port=8888 --no-browser --ServerApp.token='' --ServerApp.base_url=/web/jupyter/ --ServerApp.root_dir=/home/coder",
	"marimo":          "marimo edit --host 127.0.0.1 --port 2718 --no-token --headless",
	"glances":         "glances -w -B 127.0.0.1 -p 61208",
	"syncthing":       "syncthing serve --no-browser --gui-address=127.0.0.1:8384",
	"gitea":           "gitea web -p 3000",
	"sqlite-web":      "sqlite_web -H 127.0.0.1 -p 8085 --no-browser",
	"neovim":          "nvim",
	"helix":           "hx",
	"ripgrep":         "rg",
	"github-cli":      "gh",
	"gh":              "gh",
	"openssh":         "ssh",
	"lazygit":         "lazygit",
	"yazi":            "yazi",
	"bottom":          "btm",
	"superfile":       "spf",
	"ttyd":            "ttyd",
	"terminal":        "bash",
}

var defaultWebPorts = map[string]int{
	"code-server": 8080,
	"opencode":    4096,
	"filebrowser": 8082,
	"dufs":        8083,
	"miniserve":   8084,
	"sqlite-web":  8085,
	"jupyter":     8888,
	"marimo":      2718,
	"glances":     61208,
	"syncthing":   8384,
	"gitea":       3000,
}

// AgyDaemonConfig controls the built-in always-on `agy remote-control` daemon supervisor.
type AgyDaemonConfig struct {
	Enabled      bool   `json:"enabled"`
	InstanceName string `json:"instanceName,omitempty"`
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
	return filepath.Base(fields[0]) == "agy"
}

// ResolveLaunch computes the effective launch command and per-app env overrides for an app.
func ResolveLaunch(name string, meta AppMeta) (string, []string) {
	cmd := strings.TrimSpace(meta.Cmd)
	if cmd == "" || cmd == name {
		if def, ok := defaultAppCmds[name]; ok {
			cmd = def
		} else if cmd == "" {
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

// NixConfig holds declarative Nix environment settings for DevDeck-nix.
type NixConfig struct {
	Name        string             `json:"name"`
	Channel     string             `json:"channel"`     // e.g. github:NixOS/nixpkgs/nixpkgs-unstable
	AllowUnfree bool               `json:"allowUnfree"`
	Port        int                `json:"port"`
	SharedHome  bool               `json:"sharedHome"`
	Username    string             `json:"username"`
	UID         int                `json:"uid"`
	GID         int                `json:"gid"`
	Shell       string             `json:"shell"`
	Workdir     string             `json:"workdir"`
	Timezone    string             `json:"timezone"`
	NixPackages []string           `json:"nixPackages"`
	EnvVars     []EnvVar           `json:"envVars"`
	AppMeta     map[string]AppMeta `json:"appMeta"`
	AgyDaemon   AgyDaemonConfig    `json:"agyDaemon"`
	CustomNix   string             `json:"customNix"`
}

func DefaultConfig() NixConfig {
	return NixConfig{
		Name:        "DevDeck Nix",
		Channel:     "github:NixOS/nixpkgs/nixpkgs-unstable",
		AllowUnfree: true,
		Port:        7691,
		SharedHome:  true,
		Username:    "coder",
		UID:         1000,
		GID:         1000,
		Shell:       "/bin/bash",
		Workdir:     "/home/coder",
		Timezone:    "UTC",
		NixPackages: []string{"neovim", "tmux", "git", "curl", "ripgrep", "fd", "jq", "unzip", "openssh"},
		EnvVars:     []EnvVar{{Key: "TERM", Value: "xterm-256color"}},
		AppMeta: map[string]AppMeta{
			"terminal": {Label: "Terminal", Mode: "terminal", Cmd: "bash", Pinned: boolPtr(true)},
			"neovim":   {Label: "Neovim", Mode: "terminal", Cmd: "nvim", Pinned: boolPtr(true)},
			"tmux":     {Label: "Tmux", Mode: "terminal", Cmd: "tmux", Pinned: boolPtr(true)},
			"git":      {Mode: "terminal", Cmd: "git", Pinned: boolPtr(false)},
			"curl":     {Mode: "terminal", Cmd: "curl", Pinned: boolPtr(false)},
			"ripgrep":  {Mode: "terminal", Cmd: "rg --help", Pinned: boolPtr(false)},
			"fd":       {Mode: "terminal", Cmd: "fd", Pinned: boolPtr(false)},
			"jq":       {Mode: "terminal", Cmd: "jq", Pinned: boolPtr(false)},
			"unzip":    {Mode: "terminal", Cmd: "unzip", Pinned: boolPtr(false)},
			"openssh":  {Mode: "terminal", Cmd: "ssh", Pinned: boolPtr(false)},
		},
		AgyDaemon: AgyDaemonConfig{Enabled: false, InstanceName: "devdeck-nix-agy"},
		CustomNix: "",
	}
}

type Files struct {
	FlakeNix   string `json:"flakeNix"`
	Dockerfile string `json:"dockerfile"`
	Compose    string `json:"compose"`
	Env        string `json:"env"`
}

type System struct {
	Status           string    `json:"status"` // running, building, stopped, error
	Dirty            bool      `json:"dirty"`
	ActiveGeneration string    `json:"activeGeneration,omitempty"`
	Config           NixConfig `json:"config"`
	UpdatedAt        string    `json:"updatedAt"`
	LastBuildAt      string    `json:"lastBuildAt,omitempty"`
	LastError        string    `json:"lastError,omitempty"`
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
	_ = os.MkdirAll(filepath.Join(dataDir, "generations"), 0o755)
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

func RenderFiles(c NixConfig) Files {
	return Files{
		FlakeNix:   RenderFlakeNix(c),
		Dockerfile: RenderDockerfile(c),
		Compose:    RenderCompose(c),
		Env:        RenderEnv(c),
	}
}

func cleanPkgList(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func RenderFlakeNix(c NixConfig) string {
	c = NormalizeConfig(c)
	pkgs := cleanPkgList(c.NixPackages)
	needsStableCodeServer := false
	for _, p := range pkgs {
		if p == "code-server" && !strings.Contains(c.Channel, "nixos-26.05") {
			needsStableCodeServer = true
			break
		}
	}
	var b strings.Builder
	b.WriteString("{\n")
	fmt.Fprintf(&b, "  description = %q;\n\n", c.Name+" declarative Nix environment")
	b.WriteString("  inputs = {\n")
	fmt.Fprintf(&b, "    nixpkgs.url = %q;\n", c.Channel)
	if needsStableCodeServer {
		// Hydra's cached binary for code-server lives on nixos-26.05 (code-server-4.115.0).
		// Pulling it from nixpkgs-stable avoids compiling VS Code from source on rebuild.
		b.WriteString("    nixpkgs-stable.url = \"github:NixOS/nixpkgs/nixos-26.05\";\n")
	}
	b.WriteString("  };\n\n")
	if needsStableCodeServer {
		b.WriteString("  outputs = { self, nixpkgs, nixpkgs-stable }:\n")
	} else {
		b.WriteString("  outputs = { self, nixpkgs }:\n")
	}
	b.WriteString("    let\n")
	b.WriteString("      system = \"x86_64-linux\";\n")
	b.WriteString("      pkgs = import nixpkgs {\n")
	b.WriteString("        inherit system;\n")
	fmt.Fprintf(&b, "        config.allowUnfree = %t;\n", c.AllowUnfree)
	b.WriteString("      };\n")
	if needsStableCodeServer {
		b.WriteString("      pkgsStable = import nixpkgs-stable {\n")
		b.WriteString("        inherit system;\n")
		fmt.Fprintf(&b, "        config.allowUnfree = %t;\n", c.AllowUnfree)
		b.WriteString("      };\n")
	}
	b.WriteString("    in {\n")
	b.WriteString("      packages.${system}.default = pkgs.buildEnv {\n")
	b.WriteString("        name = \"devdeck-nix-env\";\n")
	b.WriteString("        paths = with pkgs; [\n")
	for _, p := range pkgs {
		if p == "code-server" && needsStableCodeServer {
			b.WriteString("          pkgsStable.code-server\n")
		} else {
			fmt.Fprintf(&b, "          %s\n", p)
		}
	}
	b.WriteString("        ];\n")
	b.WriteString("        ignoreCollisions = true;\n")
	b.WriteString("      };\n")
	if strings.TrimSpace(c.CustomNix) != "" {
		b.WriteString("\n      # Custom notes / snippet\n")
		for _, line := range strings.Split(strings.TrimRight(c.CustomNix, "\n"), "\n") {
			fmt.Fprintf(&b, "      # %s\n", line)
		}
	}
	b.WriteString("    };\n")
	b.WriteString("}\n")
	return b.String()
}

// RenderDockerfile exports a standalone reproducible Dockerfile using this exact Nix config.
func RenderDockerfile(c NixConfig) string {
	c = NormalizeConfig(c)
	homeDir := "/home/" + c.Username
	var b strings.Builder
	b.WriteString("# Exported by DevDeck Nix — standalone reproducible Dockerfile\n")
	b.WriteString("FROM debian:bookworm-slim\n\n")
	b.WriteString("ENV DEBIAN_FRONTEND=noninteractive \\\n")
	fmt.Fprintf(&b, "    HOME=%s \\\n", homeDir)
	fmt.Fprintf(&b, "    TZ=%s \\\n", c.Timezone)
	fmt.Fprintf(&b, "    PORT=%d \\\n", c.Port)
	b.WriteString("    PATH=/data/profile/bin:/nix/var/nix/profiles/default/bin:" + homeDir + "/.local/bin:/usr/local/bin:/usr/bin:/bin\n\n")
	b.WriteString("RUN apt-get update && apt-get install -y --no-install-recommends \\\n")
	b.WriteString("      ca-certificates curl git jq openssh-client xz-utils sudo procps \\\n")
	b.WriteString("    && rm -rf /var/lib/apt/lists/* \\\n")
	fmt.Fprintf(&b, "    && groupadd -g %d %s \\\n", c.GID, c.Username)
	fmt.Fprintf(&b, "    && useradd -m -u %d -g %d -s %s %s \\\n", c.UID, c.GID, c.Shell, c.Username)
	fmt.Fprintf(&b, "    && mkdir -p /nix /data && chown -R %d:%d /nix /data\n\n", c.UID, c.GID)
	b.WriteString("RUN mkdir -p /etc/nix && printf 'experimental-features = nix-command flakes\\nsandbox = false\\nfilter-syscalls = false\\nbuild-users-group =\\n' > /etc/nix/nix.conf\n\n")
	fmt.Fprintf(&b, "USER %d:%d\n", c.UID, c.GID)
	fmt.Fprintf(&b, "WORKDIR %s\n\n", c.Workdir)
	b.WriteString("RUN curl -fsSL https://nixos.org/nix/install | sh -s -- --no-daemon\n\n")
	b.WriteString("COPY --chown=1000:1000 flake.nix /data/flake.nix\n")
	b.WriteString("RUN nix --extra-experimental-features 'nix-command flakes' build --out-link /data/profile path:/data\n\n")
	for _, ev := range c.EnvVars {
		if strings.TrimSpace(ev.Key) == "" {
			continue
		}
		fmt.Fprintf(&b, "ENV %s=%q\n", ev.Key, ev.Value)
	}
	fmt.Fprintf(&b, "\nEXPOSE %d\n", c.Port)
	b.WriteString("CMD [\"/bin/bash\"]\n")
	return b.String()
}

func collectExposedPorts(c NixConfig) []int {
	seen := map[int]bool{c.Port: true}
	for _, m := range c.AppMeta {
		if m.Mode == "web" && m.Port > 0 && m.Port <= 65535 {
			seen[m.Port] = true
		}
	}
	ports := make([]int, 0, len(seen))
	for p := range seen {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	return ports
}

func RenderCompose(c NixConfig) string {
	c = NormalizeConfig(c)
	homeDir := "/home/" + c.Username
	var b strings.Builder
	b.WriteString("services:\n")
	b.WriteString("  devdeck-nix:\n")
	b.WriteString("    image: ghcr.io/gsingh704/devdeck-nix:latest\n")
	b.WriteString("    container_name: devdeck-nix\n")
	b.WriteString("    hostname: devdeck-nix-agy\n")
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
	b.WriteString("      - ./nix:/nix\n")
	if c.SharedHome {
		fmt.Fprintf(&b, "      - ${SHARED_DEV_HOME:-/home/coder}:%s\n", homeDir)
	}
	return b.String()
}

func RenderEnv(c NixConfig) string {
	c = NormalizeConfig(c)
	var b strings.Builder
	fmt.Fprintf(&b, "PORT=%d\n", c.Port)
	fmt.Fprintf(&b, "NIX_CHANNEL=%s\n", c.Channel)
	fmt.Fprintf(&b, "NIX_ALLOW_UNFREE=%t\n", c.AllowUnfree)
	b.WriteString("SHARED_DEV_HOME=/home/coder\n")
	for _, ev := range c.EnvVars {
		if strings.TrimSpace(ev.Key) == "" {
			continue
		}
		fmt.Fprintf(&b, "%s=%s\n", ev.Key, ev.Value)
	}
	return b.String()
}

func NormalizeConfig(c NixConfig) NixConfig {
	def := DefaultConfig()
	if strings.TrimSpace(c.Name) == "" {
		c.Name = def.Name
	}
	if strings.TrimSpace(c.Channel) == "" {
		c.Channel = def.Channel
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
	if strings.TrimSpace(c.Timezone) == "" {
		c.Timezone = def.Timezone
	}
	if c.NixPackages == nil {
		c.NixPackages = def.NixPackages
	}
	if c.EnvVars == nil {
		c.EnvVars = def.EnvVars
	}
	if c.AppMeta == nil {
		c.AppMeta = map[string]AppMeta{}
	}
	for _, p := range c.NixPackages {
		if port, isWeb := defaultWebPorts[p]; isWeb {
			meta := c.AppMeta[p]
			if meta.Mode == "" {
				meta.Mode = "web"
			}
			if meta.Mode == "web" && meta.Port <= 0 {
				meta.Port = port
			}
			if strings.TrimSpace(meta.Cmd) == "" {
				meta.Cmd = defaultAppCmds[p]
			}
			c.AppMeta[p] = meta
		}
	}
	if strings.TrimSpace(c.AgyDaemon.InstanceName) == "" {
		c.AgyDaemon.InstanceName = "devdeck-nix-agy"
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
	return SystemDetail{System: sys, Files: s.readFilesLocked(sys.Config)}, nil
}

func (s *Store) Save(cfg NixConfig, manualFiles *Files) (SystemDetail, error) {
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
		if strings.TrimSpace(manualFiles.FlakeNix) != "" {
			files.FlakeNix = manualFiles.FlakeNix
		}
		if strings.TrimSpace(manualFiles.Compose) != "" {
			files.Compose = manualFiles.Compose
		}
		if strings.TrimSpace(manualFiles.Env) != "" {
			files.Env = manualFiles.Env
		}
		files.Dockerfile = RenderDockerfile(sys.Config)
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

func (s *Store) SetActiveGeneration(gen string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sys, err := s.readMetaLocked()
	if err != nil {
		return err
	}
	sys.ActiveGeneration = gen
	sys.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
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

func (s *Store) readFilesLocked(cfg NixConfig) Files {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(s.dir, name))
		if err != nil {
			return ""
		}
		return string(b)
	}
	rendered := RenderFiles(cfg)
	flake := read("flake.nix")
	if flake == "" {
		flake = rendered.FlakeNix
	}
	compose := read("compose.yaml")
	if compose == "" {
		compose = rendered.Compose
	}
	env := read(".env")
	if env == "" {
		env = rendered.Env
	}
	return Files{
		FlakeNix:   flake,
		Dockerfile: rendered.Dockerfile,
		Compose:    compose,
		Env:        env,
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
	if err := os.WriteFile(filepath.Join(s.dir, "flake.nix"), []byte(f.FlakeNix), 0o644); err != nil {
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
