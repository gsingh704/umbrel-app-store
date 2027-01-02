// Curated nixpkgs developer marketplace for DevDeck Nix.
// Every package name is a nixpkgs attribute (no Arch/AUR -bin suffixes).
window.DEVDECK_CATALOG = [
  // AI Coding Agents
  { name: "antigravity-cli", label: "Antigravity CLI", category: "AI Agents", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "agy", icon: "rocket", desc: "Google Antigravity terminal agent (installs agy)." },
  { name: "opencode", label: "OpenCode (Web)", category: "AI Agents", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 4096, cmd: "opencode web --hostname 127.0.0.1 --port 4096", icon: "sparkles", desc: "Open-source AI coding agent with native browser UI." },
  { name: "claude-code", label: "Claude Code", category: "AI Agents", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "claude", icon: "bot", desc: "Anthropic's autonomous terminal coding agent." },
  { name: "aider-chat", label: "Aider", category: "AI Agents", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "aider", icon: "message-square-code", desc: "Git-native AI pair programmer in your terminal." },
  { name: "aichat", label: "AIChat", category: "AI Agents", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "aichat", icon: "terminal", desc: "All-in-one LLM CLI/REPL with shell assistant and RAG." },

  // Editors, IDEs & Notebooks
  { name: "code-server", label: "VS Code (Web)", category: "Editors & IDEs", source: "nixpkgs", repo: "nixos-26.05", kind: "web", mode: "web", port: 8080, cmd: "code-server --bind-addr 127.0.0.1:8080 --auth none --disable-telemetry --disable-update-check /home/coder", icon: "code-2", desc: "Native VS Code in the browser (uses cached nixos-26.05 binary for fast installs)." },
  { name: "neovim", label: "Neovim", category: "Editors & IDEs", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "nvim", icon: "file-pen-line", desc: "Hyperextensible modal code editor." },
  { name: "helix", label: "Helix", category: "Editors & IDEs", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "hx", icon: "square-code", desc: "Post-modern Rust modal editor with built-in LSP & tree-sitter." },
  { name: "micro", label: "Micro", category: "Editors & IDEs", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "micro", icon: "file-text", desc: "Modern terminal editor with familiar Ctrl-S/Ctrl-C bindings." },
  { name: "jupyter", label: "Jupyter", category: "Editors & IDEs", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 8888, cmd: "jupyter lab --ip=127.0.0.1 --port=8888 --no-browser --ServerApp.token='' --ServerApp.base_url=/web/jupyter/ --ServerApp.root_dir=/home/coder", icon: "flask-conical", desc: "Native browser notebooks, editor & data workbench." },
  { name: "marimo", label: "marimo", category: "Editors & IDEs", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 2718, cmd: "marimo edit --host 127.0.0.1 --port 2718 --no-token --headless", icon: "sparkles", desc: "Modern reactive Python notebook web app." },

  // File Managers
  { name: "filebrowser", label: "FileBrowser", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 8082, cmd: "filebrowser -a 127.0.0.1 -p 8082 -b /web/filebrowser -r /home/coder --noauth", icon: "hard-drive", desc: "Clean native web file manager & editor for /home/coder." },
  { name: "dufs", label: "dufs", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 8083, cmd: "dufs -b 127.0.0.1 -p 8083 --path-prefix /web/dufs -A /home/coder", icon: "folder-sync", desc: "Ultra-light Rust web file server with upload, edit & search." },
  { name: "miniserve", label: "miniserve", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 8084, cmd: "miniserve --interfaces 127.0.0.1 --port 8084 --upload-files /home/coder", icon: "upload", desc: "Instant Rust HTTP file browser & uploader." },
  { name: "yazi", label: "Yazi", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "yazi", icon: "folder-open", desc: "Blazing-fast async Rust terminal file manager." },
  { name: "superfile", label: "superfile", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "spf", icon: "folder-kanban", desc: "Pretty, modern TUI file manager with tabs & previews." },
  { name: "ranger", label: "Ranger", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "ranger", icon: "folders", desc: "Classic Vim-keybinding console file manager." },
  { name: "mc", label: "Midnight Cmd", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "mc", icon: "columns-2", desc: "Dual-pane file manager with built-in viewer/editor." },
  { name: "ncdu", label: "ncdu", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "ncdu", icon: "pie-chart", desc: "Interactive disk usage analyzer." },
  { name: "dust", label: "dust", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "dust", icon: "bar-chart-2", desc: "Intuitive Rust disk usage tree viewer." },
  { name: "syncthing", label: "Syncthing", category: "Files", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 8384, cmd: "syncthing serve --no-browser --gui-address=127.0.0.1:8384", icon: "folder-sync", desc: "Continuous P2P folder sync with native web UI." },

  // Git
  { name: "lazygit", label: "Lazygit", category: "Git", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "lazygit", icon: "git-branch", desc: "Fast terminal UI for git commands." },
  { name: "gitui", label: "gitui", category: "Git", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "gitui", icon: "git-commit-horizontal", desc: "Blazing-fast Rust TUI for git." },
  { name: "gh", label: "GitHub CLI", category: "Git", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "gh", icon: "github", desc: "Official GitHub command line tool." },
  { name: "delta", label: "delta", category: "Git", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "delta --help", icon: "file-diff", desc: "Syntax-highlighting pager for git diffs." },
  { name: "gitea", label: "Gitea", category: "Git", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 3000, cmd: "gitea web -p 3000", icon: "git-branch", desc: "Lightweight self-hosted Git web UI." },

  // DB & API
  { name: "lazysql", label: "LazySQL", category: "DB & API", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "lazysql", icon: "database", desc: "Cross-platform TUI database management tool." },
  { name: "sqlite-web", label: "SQLite Web", category: "DB & API", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 8085, cmd: "sqlite_web -H 127.0.0.1 -p 8085 --no-browser", icon: "database", desc: "Browser-based SQLite database explorer." },
  { name: "atac", label: "ATAC", category: "DB & API", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "atac", icon: "send", desc: "Arguably a Terminal API Client (Postman in TUI)." },
  { name: "posting", label: "Posting", category: "DB & API", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "posting", icon: "globe", desc: "Modern HTTP client TUI." },
  { name: "xh", label: "xh", category: "DB & API", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "xh --help", icon: "terminal", desc: "Friendly and fast tool for sending HTTP requests." },
  { name: "glow", label: "Glow", category: "DB & API", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "glow", icon: "book-open", desc: "Interactive terminal Markdown reader." },

  // System & Multiplexers
  { name: "glances", label: "Glances (Web)", category: "System", source: "nixpkgs", repo: "nixpkgs", kind: "web", mode: "web", port: 61208, cmd: "glances -w -B 127.0.0.1 -p 61208", icon: "activity", desc: "Native web + TUI real-time system monitor." },
  { name: "zellij", label: "Zellij", category: "System", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "zellij", icon: "layout-panel-left", desc: "Next-gen terminal workspace & pane manager." },
  { name: "tmux", label: "Tmux", category: "System", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "tmux", icon: "columns-2", desc: "Classic persistent terminal multiplexer." },
  { name: "btop", label: "btop", category: "System", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "btop", icon: "gauge", desc: "Visual TUI resource & process monitor." },
  { name: "bottom", label: "bottom", category: "System", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "btm", icon: "bar-chart-2", desc: "Customizable Rust system monitor TUI." },
  { name: "duf", label: "duf", category: "System", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "duf", icon: "disc-3", desc: "Clean disk usage/free overview utility." },

  // Dev Infra & Mobile
  { name: "android-tools", label: "Android Tools", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "adb version", icon: "smartphone", desc: "Android SDK platform tools (adb, fastboot)." },
  { name: "lazydocker", label: "Lazydocker", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "lazydocker", icon: "container", desc: "Simple terminal UI for Docker & Compose." },
  { name: "k9s", label: "k9s", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "tui", mode: "terminal", cmd: "k9s", icon: "network", desc: "Fast keyboard-driven Kubernetes cluster TUI." },
  { name: "mise", label: "mise", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "mise --help", icon: "layers", desc: "Polyglot runtime & tool version manager." },
  { name: "uv", label: "uv", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "uv --help", icon: "zap", desc: "Ultra-fast Python package & project manager." },
  { name: "just", label: "just", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "just --list", icon: "list-checks", desc: "Handy command runner for project recipes." },
  { name: "fzf", label: "fzf", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "fzf", icon: "list-filter", desc: "General-purpose command-line fuzzy finder." },
  { name: "bat", label: "bat", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "bat --help", icon: "file-code", desc: "cat clone with syntax highlighting & Git integration." },
  { name: "eza", label: "eza", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "eza -la --icons", icon: "list", desc: "Modern replacement for ls." },
  { name: "zoxide", label: "zoxide", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "zoxide --help", icon: "navigation", desc: "Smarter cd command that learns your directories." },
  { name: "starship", label: "Starship", category: "Dev Infra", source: "nixpkgs", repo: "nixpkgs", kind: "cli", mode: "terminal", cmd: "starship --help", icon: "chevron-right", desc: "Minimal, fast, customizable shell prompt." },
];
