package packages

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

type Package struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Repo        string `json:"repo"`   // nixpkgs-unstable, nixos-24.11, etc.
	Source      string `json:"source"` // nixpkgs
	Description string `json:"description"`
}

type SearchResult struct {
	Query   string    `json:"query"`
	Source  string    `json:"source"`
	Results []Package `json:"results"`
	Errors  []string  `json:"errors,omitempty"`
}

type Client struct {
	http    *http.Client
	mu      sync.Mutex
	cache   map[string]cacheEntry
	channel string
}

type cacheEntry struct {
	at   time.Time
	data SearchResult
}

func NewClient() *Client {
	return &Client{
		http:    &http.Client{Timeout: 10 * time.Second},
		cache:   map[string]cacheEntry{},
		channel: "github:NixOS/nixpkgs/nixpkgs-unstable",
	}
}

func (c *Client) SetChannel(ch string) {
	c.mu.Lock()
	if strings.TrimSpace(ch) != "" && ch != c.channel {
		c.channel = strings.TrimSpace(ch)
		c.cache = map[string]cacheEntry{}
	}
	c.mu.Unlock()
}

func (c *Client) Search(ctx context.Context, query, source string) SearchResult {
	q := strings.TrimSpace(query)
	res := SearchResult{Query: q, Source: "nixpkgs", Results: []Package{}}
	if len(q) < 2 {
		return res
	}

	c.mu.Lock()
	ch := c.channel
	key := ch + ":" + strings.ToLower(q)
	if e, ok := c.cache[key]; ok && time.Since(e.at) < 10*time.Minute {
		c.mu.Unlock()
		return e.data
	}
	c.mu.Unlock()

	if _, err := exec.LookPath("nix"); err == nil {
		items, err := c.searchNixCLI(ctx, ch, q)
		if err == nil && len(items) > 0 {
			res.Results = items
			c.mu.Lock()
			c.cache[key] = cacheEntry{at: time.Now(), data: res}
			c.mu.Unlock()
			return res
		}
		if err != nil {
			res.Errors = append(res.Errors, "nix search fallback: "+err.Error())
		}
	}

	res.Results = searchCuratedFallback(q)
	return res
}

func (c *Client) searchNixCLI(ctx context.Context, channel, query string) ([]Package, error) {
	sctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(sctx, "nix",
		"--extra-experimental-features", "nix-command flakes",
		"search", "--json", channel, query,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var raw map[string]struct {
		PName       string `json:"pname"`
		Version     string `json:"version"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	items := make([]Package, 0, len(raw))
	for attr, info := range raw {
		// Strip "legacyPackages.x86_64-linux." prefix
		name := attr
		if idx := strings.LastIndex(attr, "."); idx >= 0 {
			parts := strings.Split(attr, ".")
			if len(parts) >= 3 && parts[0] == "legacyPackages" {
				name = strings.Join(parts[2:], ".")
			} else {
				name = attr[idx+1:]
			}
		}
		items = append(items, Package{
			Name:        name,
			Version:     info.Version,
			Repo:        "nixpkgs",
			Source:      "nixpkgs",
			Description: info.Description,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	if len(items) > 40 {
		items = items[:40]
	}
	return items, nil
}

var fallbackPkgs = []Package{
	{Name: "neovim", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Vim-fork focused on extensibility and usability"},
	{Name: "tmux", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Terminal multiplexer"},
	{Name: "lazygit", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Simple terminal UI for git commands"},
	{Name: "lazydocker", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Terminal UI for Docker"},
	{Name: "yazi", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Blazing fast terminal file manager"},
	{Name: "zellij", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Terminal workspace with batteries included"},
	{Name: "btop", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Monitor of resources"},
	{Name: "bottom", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Cross-platform graphical process/system monitor"},
	{Name: "helix", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Post-modern modal text editor"},
	{Name: "micro", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Modern and intuitive terminal-based text editor"},
	{Name: "ripgrep", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Fast recursive search tool"},
	{Name: "fd", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Simple, fast and user-friendly alternative to find"},
	{Name: "jq", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Lightweight and flexible command-line JSON processor"},
	{Name: "fzf", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Command-line fuzzy finder"},
	{Name: "bat", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "cat clone with syntax highlighting"},
	{Name: "eza", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Modern replacement for ls"},
	{Name: "gh", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "GitHub CLI tool"},
	{Name: "git", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Distributed version control system"},
	{Name: "nodejs", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Event-driven I/O framework for V8"},
	{Name: "python3", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "High-level dynamically-typed programming language"},
	{Name: "go", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Go programming language"},
	{Name: "rustc", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Safe, concurrent, practical language"},
	{Name: "cargo", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Downloads your Rust project dependencies and builds your project"},
	{Name: "android-tools", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Android SDK platform tools (adb, fastboot)"},
	{Name: "code-server", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Run VS Code on any machine anywhere and access it in the browser"},
	{Name: "opencode", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "AI coding agent for the terminal"},
	{Name: "claude-code", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Agentic coding tool for the terminal"},
	{Name: "gemini-cli", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Gemini CLI agent"},
	{Name: "filebrowser", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Web file manager"},
	{Name: "dufs", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "File server supporting static serving, uploading, searching"},
	{Name: "glances", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Cross-platform curses-based monitoring tool"},
	{Name: "k9s", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Kubernetes CLI to manage your clusters in style"},
	{Name: "sqlite-web", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Web-based SQLite database browser"},
	{Name: "syncthing", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Open source continuous file synchronization"},
	{Name: "miniserve", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "CLI tool to serve files and dirs over HTTP"},
	{Name: "starship", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Minimal, blazing fast, and customizable prompt"},
	{Name: "zoxide", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Smarter cd command"},
	{Name: "htop", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Interactive process viewer"},
	{Name: "curl", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Command line tool for transferring files with URL syntax"},
	{Name: "openssh", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "SSH client and server tools"},
	{Name: "unzip", Version: "unstable", Repo: "nixpkgs", Source: "nixpkgs", Description: "Extraction utility for archives compressed in .zip format"},
}

func searchCuratedFallback(q string) []Package {
	ql := strings.ToLower(q)
	out := []Package{}
	for _, p := range fallbackPkgs {
		if strings.Contains(strings.ToLower(p.Name), ql) || strings.Contains(strings.ToLower(p.Description), ql) {
			out = append(out, p)
		}
	}
	return out
}
