// Verified Dec 2026 Arch Linux (extra) & AUR curated developer marketplace.
// Web-native & TUI/CLI-first — every package name checked live on archlinux.org / aur.archlinux.org.
window.DEVDECK_CATALOG = [
  // AI Coding Agents (CLI / TUI / Native Web)
  { name: "opencode", label: "OpenCode (Web)", category: "AI Agents", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 4096, cmd: "opencode web --hostname 127.0.0.1 --port 4096", icon: "sparkles", desc: "Open-source AI coding agent with native browser UI (or switch to TUI in gear)." },
  { name: "claude-code", label: "Claude Code", category: "AI Agents", source: "aur", repo: "aur", kind: "cli", mode: "terminal", cmd: "claude", icon: "bot", desc: "Anthropic's autonomous terminal coding agent with MCP & subagents." },
  { name: "openai-codex", label: "Codex CLI", category: "AI Agents", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "codex", icon: "cpu", desc: "OpenAI's open-source terminal coding agent." },
  { name: "gemini-cli", label: "Gemini CLI", category: "AI Agents", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "gemini", icon: "stars", desc: "Google's open-source CLI agent for large-context codebases." },
  { name: "antigravity-cli", label: "Antigravity CLI", category: "AI Agents", source: "aur", repo: "aur", kind: "cli", mode: "terminal", cmd: "agy", icon: "rocket", desc: "Google Antigravity terminal agent." },
  { name: "aider-chat", label: "Aider", category: "AI Agents", source: "aur", repo: "aur", kind: "cli", mode: "terminal", cmd: "aider", icon: "message-square-code", desc: "Git-native AI pair programmer in your terminal." },
  { name: "aichat", label: "AIChat", category: "AI Agents", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "aichat", icon: "terminal", desc: "All-in-one LLM CLI/REPL with shell assistant and RAG." },

  // Editors, IDEs & Notebooks (Native Web & TUI first)
  { name: "code-server", label: "VS Code (Web)", category: "Editors & IDEs", source: "aur", repo: "aur", kind: "web", mode: "web", port: 8080, cmd: "code-server --bind-addr 127.0.0.1:8080 --auth none /home/coder", icon: "code-2", desc: "Native VS Code right in your browser — crisp fonts, zero VNC overhead." },
  { name: "neovim", label: "Neovim", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "nvim", icon: "file-pen-line", desc: "Hyperextensible modal code editor." },
  { name: "helix", label: "Helix", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "hx", icon: "square-code", desc: "Post-modern Rust modal editor with built-in LSP & tree-sitter." },
  { name: "micro", label: "Micro", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "micro", icon: "file-text", desc: "Modern terminal editor with familiar Ctrl-S/Ctrl-C bindings." },
  { name: "jupyterlab", label: "JupyterLab", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 8888, cmd: "jupyter lab --ip=127.0.0.1 --port=8888 --no-browser --ServerApp.token='' --ServerApp.base_url=/web/jupyterlab/ --ServerApp.root_dir=/home/coder", icon: "flask-conical", desc: "Native browser notebooks, editor & data workbench." },
  { name: "marimo", label: "marimo", category: "Editors & IDEs", source: "aur", repo: "aur", kind: "web", mode: "web", port: 2718, cmd: "marimo edit --host 127.0.0.1 --port 2718 --no-token --headless", icon: "sparkles", desc: "Modern reactive Python notebook web app." },
  { name: "antigravity", label: "Antigravity IDE", category: "Editors & IDEs", source: "aur", repo: "aur", kind: "gui", mode: "gui", cmd: "antigravity", icon: "monitor", desc: "Desktop-only Electron IDE (runs via built-in noVNC desktop)." },

  // File Managers (Web & TUI)
  { name: "filebrowser-bin", label: "FileBrowser", category: "Files", source: "aur", repo: "aur", kind: "web", mode: "web", port: 8082, cmd: "filebrowser -a 127.0.0.1 -p 8082 -b /web/filebrowser-bin -r /home/coder --noauth", icon: "hard-drive", desc: "Clean native web file manager & editor for /home/coder." },
  { name: "dufs-bin", label: "dufs", category: "Files", source: "aur", repo: "aur", kind: "web", mode: "web", port: 8083, cmd: "dufs -b 127.0.0.1 -p 8083 --path-prefix /web/dufs-bin -A /home/coder", icon: "folder-sync", desc: "Ultra-light prebuilt Rust web file server with upload, edit & search." },
  { name: "miniserve", label: "miniserve", category: "Files", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 8084, cmd: "miniserve --interfaces 127.0.0.1 --port 8084 --upload-files /home/coder", icon: "upload", desc: "Instant Rust HTTP file browser & uploader." },
  { name: "yazi", label: "Yazi", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "yazi", icon: "folder-open", desc: "Blazing-fast Rust terminal file manager with previews." },
  { name: "superfile", label: "Superfile", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "spf", icon: "folders", desc: "Modern, polished multi-pane TUI file manager." },
  { name: "ranger", label: "Ranger", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "ranger", icon: "folder-tree", desc: "Classic Vim-keybinding console file manager." },
  { name: "mc", label: "Midnight Cmdr", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "mc", icon: "columns-2", desc: "Dual-pane visual terminal file manager." },
  { name: "ncdu", label: "ncdu", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "ncdu", icon: "pie-chart", desc: "Fast interactive disk usage analyzer." },
  { name: "dust", label: "dust", category: "Files", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "dust", icon: "bar-chart-3", desc: "Intuitive visual tree view of disk usage." },

  // Git & VCS
  { name: "lazygit", label: "Lazygit", category: "Git", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "lazygit", icon: "git-graph", desc: "Keyboard-first TUI for staging, rebasing, and git logs." },
  { name: "gitui", label: "GitUI", category: "Git", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "gitui", icon: "git-branch", desc: "Fast Rust terminal UI for large Git repositories." },
  { name: "github-cli", label: "GitHub CLI", category: "Git", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "gh", icon: "git-pull-request", desc: "Official gh CLI for PRs, issues, actions, and releases." },
  { name: "git-delta", label: "Delta", category: "Git", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "delta --help", icon: "file-diff", desc: "Syntax-highlighting pager for git diffs and grep." },

  // Database, HTTP & Docs
  { name: "rainfrog", label: "Rainfrog", category: "DB & API", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "rainfrog", icon: "database", desc: "Lightweight Vim-style TUI client for Postgres/SQLite/MySQL." },
  { name: "harlequin", label: "Harlequin", category: "DB & API", source: "aur", repo: "aur", kind: "tui", mode: "terminal", cmd: "harlequin", icon: "table-2", desc: "Full SQL IDE in your terminal (DuckDB, Postgres, SQLite)." },
  { name: "lazysql-bin", label: "LazySQL", category: "DB & API", source: "aur", repo: "aur", kind: "tui", mode: "terminal", cmd: "lazysql", icon: "database-zap", desc: "Cross-platform prebuilt TUI database management tool." },
  { name: "atac", label: "ATAC", category: "DB & API", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "atac", icon: "send", desc: "Offline Rust Postman/Insomnia alternative in the terminal." },
  { name: "posting", label: "Posting", category: "DB & API", source: "aur", repo: "aur", kind: "tui", mode: "terminal", cmd: "posting", icon: "webhook", desc: "Modern Textual-based HTTP API client TUI." },
  { name: "xh", label: "xh", category: "DB & API", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "xh --help", icon: "globe", desc: "Friendly, fast HTTPie clone written in Rust." },
  { name: "glow", label: "Glow", category: "DB & API", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "glow", icon: "book-open", desc: "Interactive terminal Markdown reader & file browser." },

  // System & Multiplexers
  { name: "glances", label: "Glances (Web)", category: "System", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 61208, cmd: "glances -w -B 127.0.0.1 -p 61208", icon: "activity", desc: "Native web + TUI real-time CPU, RAM, disk & process monitor." },
  { name: "zellij", label: "Zellij", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "zellij", icon: "layout-panel-left", desc: "Next-gen terminal workspace & pane manager." },
  { name: "tmux", label: "Tmux", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "tmux", icon: "columns-2", desc: "Classic persistent terminal multiplexer." },
  { name: "btop", label: "btop", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "btop", icon: "gauge", desc: "Visual TUI resource & process monitor." },
  { name: "bottom", label: "bottom", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "btm", icon: "bar-chart-2", desc: "Customizable Rust system monitor TUI." },
  { name: "duf", label: "duf", category: "System", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "duf", icon: "disc-3", desc: "Clean disk usage/free overview utility." },

  // Self-Hosted Web Dev Apps (native browser UIs)
  { name: "gitea", label: "Gitea", category: "Git", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 3000, cmd: "gitea web -p 3000", icon: "git-branch", desc: "Lightweight self-hosted GitHub/GitLab clone right in your browser." },
  { name: "syncthing", label: "Syncthing", category: "Files", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 8384, cmd: "syncthing serve --no-browser --gui-address=127.0.0.1:8384", icon: "folder-sync", desc: "Continuous P2P folder sync with native web UI for /home/coder." },
  { name: "netdata", label: "Netdata", category: "System", source: "pacman", repo: "extra", kind: "web", mode: "web", port: 19999, cmd: "netdata -D -i 127.0.0.1 -p 19999", icon: "activity", desc: "High-resolution real-time system & app monitoring web dashboard." },
  { name: "uptime-kuma", label: "Uptime Kuma", category: "System", source: "aur", repo: "aur", kind: "web", mode: "web", port: 3001, cmd: "uptime-kuma", icon: "gauge", desc: "Self-hosted service uptime monitor with clean web dashboard." },
  { name: "sqlite-web", label: "SQLite Web", category: "DB & API", source: "aur", repo: "aur", kind: "web", mode: "web", port: 8085, cmd: "sqlite_web -H 127.0.0.1 -p 8085 --no-browser", icon: "database", desc: "Browser-based SQLite database explorer & query editor." },

  // Dev Infra & Modern Shell
  { name: "lazydocker", label: "Lazydocker", category: "Dev Infra", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "lazydocker", icon: "container", desc: "Simple terminal UI for Docker & Compose." },
  { name: "k9s", label: "k9s", category: "Dev Infra", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "k9s", icon: "network", desc: "Fast keyboard-driven Kubernetes cluster TUI." },
  { name: "mise", label: "mise", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "mise --help", icon: "layers", desc: "Polyglot runtime & tool version manager (Node, Python, Go, Rust)." },
  { name: "uv", label: "uv", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "uv --help", icon: "zap", desc: "Ultra-fast Python package & project manager." },
  { name: "just", label: "just", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "just --list", icon: "list-checks", desc: "Handy command runner for project recipes." },
  { name: "fzf", label: "fzf", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "fzf", icon: "list-filter", desc: "General-purpose command-line fuzzy finder." },
  { name: "bat", label: "bat", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "bat --help", icon: "file-code", desc: "cat clone with syntax highlighting & Git integration." },
  { name: "eza", label: "eza", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "eza -la --icons", icon: "list", desc: "Modern replacement for ls." },
  { name: "zoxide", label: "zoxide", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "zoxide --help", icon: "navigation", desc: "Smarter cd command that learns your directories." },
  { name: "starship", label: "Starship", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "starship --help", icon: "chevron-right", desc: "Minimal, fast, customizable shell prompt." },
];
