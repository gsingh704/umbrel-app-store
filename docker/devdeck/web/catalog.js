// Verified Dec 2026 Arch Linux (extra) & AUR curated developer marketplace.
// Every package name was checked live against archlinux.org and aur.archlinux.org.
window.DEVDECK_CATALOG = [
  // AI Coding Agents
  { name: "opencode", label: "OpenCode", category: "AI Agents", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "opencode", icon: "sparkles", desc: "Open-source terminal AI coding agent supporting 75+ model providers." },
  { name: "claude-code", label: "Claude Code", category: "AI Agents", source: "aur", repo: "aur", kind: "cli", mode: "terminal", cmd: "claude", icon: "bot", desc: "Anthropic's autonomous terminal coding agent with MCP and subagents." },
  { name: "openai-codex", label: "Codex CLI", category: "AI Agents", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "codex", icon: "cpu", desc: "OpenAI's open-source terminal coding agent." },
  { name: "gemini-cli", label: "Gemini CLI", category: "AI Agents", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "gemini", icon: "stars", desc: "Google's open-source CLI agent for large-context codebases." },
  { name: "antigravity-cli", label: "Antigravity CLI", category: "AI Agents", source: "aur", repo: "aur", kind: "cli", mode: "terminal", cmd: "agy", icon: "rocket", desc: "Google Antigravity terminal agent." },
  { name: "aider-chat", label: "Aider", category: "AI Agents", source: "aur", repo: "aur", kind: "cli", mode: "terminal", cmd: "aider", icon: "message-square-code", desc: "Git-native AI pair programmer in your terminal." },
  { name: "aichat", label: "AIChat", category: "AI Agents", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "aichat", icon: "terminal", desc: "All-in-one LLM CLI/REPL with shell assistant and RAG." },

  // Editors & IDEs
  { name: "neovim", label: "Neovim", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "nvim", icon: "file-pen-line", desc: "Hyperextensible modal code editor." },
  { name: "helix", label: "Helix", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "hx", icon: "code-2", desc: "Post-modern Rust editor with built-in LSP & tree-sitter." },
  { name: "micro", label: "Micro", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "micro", icon: "file-text", desc: "Modern terminal editor with familiar Ctrl-S/Ctrl-C bindings." },
  { name: "antigravity", label: "Antigravity IDE", category: "Editors & IDEs", source: "aur", repo: "aur", kind: "gui", mode: "gui", cmd: "antigravity", icon: "monitor", desc: "Agentic desktop IDE (opens via built-in noVNC desktop)." },
  { name: "zed", label: "Zed", category: "Editors & IDEs", source: "pacman", repo: "extra", kind: "gui", mode: "gui", cmd: "zeditor", icon: "zap", desc: "High-performance Rust code editor (opens via noVNC)." },
  { name: "vscodium-bin", label: "VSCodium", category: "Editors & IDEs", source: "aur", repo: "aur", kind: "gui", mode: "gui", cmd: "codium", icon: "app-window", desc: "Telemetry-free VS Code binary (opens via noVNC)." },

  // File Managers & Disk
  { name: "yazi", label: "Yazi", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "yazi", icon: "folder-open", desc: "Blazing-fast Rust terminal file manager with previews." },
  { name: "superfile", label: "Superfile", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "spf", icon: "folders", desc: "Modern, polished multi-pane TUI file manager." },
  { name: "ranger", label: "Ranger", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "ranger", icon: "folder-tree", desc: "Classic Vim-keybinding console file manager." },
  { name: "mc", label: "Midnight Cmdr", category: "Files", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "mc", icon: "columns-2", desc: "Dual-pane visual terminal file manager." },
  { name: "filebrowser-bin", label: "FileBrowser", category: "Files", source: "aur", repo: "aur", kind: "web", mode: "web", port: 8082, cmd: "filebrowser -a 0.0.0.0 -p 8082 -r /home/coder", icon: "hard-drive", desc: "Self-hosted web file manager for /home/coder (port 8082)." },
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
  { name: "lazysql", label: "LazySQL", category: "DB & API", source: "aur", repo: "aur", kind: "tui", mode: "terminal", cmd: "lazysql", icon: "database-zap", desc: "Cross-platform TUI database management tool." },
  { name: "atac", label: "ATAC", category: "DB & API", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "atac", icon: "send", desc: "Offline Rust Postman/Insomnia alternative in the terminal." },
  { name: "posting", label: "Posting", category: "DB & API", source: "aur", repo: "aur", kind: "tui", mode: "terminal", cmd: "posting", icon: "webhook", desc: "Modern Textual-based HTTP API client TUI." },
  { name: "xh", label: "xh", category: "DB & API", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "xh --help", icon: "globe", desc: "Friendly, fast HTTPie clone written in Rust." },
  { name: "glow", label: "Glow", category: "DB & API", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "glow", icon: "book-open", desc: "Interactive terminal Markdown reader & file browser." },

  // System & Multiplexers
  { name: "zellij", label: "Zellij", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "zellij", icon: "layout-panel-left", desc: "Next-gen terminal workspace & pane manager." },
  { name: "tmux", label: "Tmux", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "tmux", icon: "columns-2", desc: "Classic persistent terminal multiplexer." },
  { name: "btop", label: "btop", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "btop", icon: "activity", desc: "Visual CPU, memory, disk, network & process monitor." },
  { name: "bottom", label: "bottom", category: "System", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "btm", icon: "gauge", desc: "Customizable Rust system monitor TUI." },
  { name: "duf", label: "duf", category: "System", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "duf", icon: "disc-3", desc: "Clean disk usage/free overview utility." },

  // Dev Infra & Modern Shell
  { name: "lazydocker", label: "Lazydocker", category: "Dev Infra", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "lazydocker", icon: "container", desc: "Simple terminal UI for Docker & Compose." },
  { name: "k9s", label: "k9s", category: "Dev Infra", source: "pacman", repo: "extra", kind: "tui", mode: "terminal", cmd: "k9s", icon: "network", desc: "Fast keyboard-driven Kubernetes cluster TUI." },
  { name: "mise", label: "mise", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "mise --help", icon: "layers", desc: "Polyglot runtime & tool version manager (Node, Python, Go, Rust)." },
  { name: "uv", label: "uv", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "uv --help", icon: "flask-conical", desc: "Ultra-fast Python package & project manager." },
  { name: "just", label: "just", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "just --list", icon: "list-checks", desc: "Handy command runner for project recipes." },
  { name: "fzf", label: "fzf", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "fzf", icon: "list-filter", desc: "General-purpose command-line fuzzy finder." },
  { name: "bat", label: "bat", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "bat --help", icon: "file-code", desc: "cat clone with syntax highlighting & Git integration." },
  { name: "eza", label: "eza", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "eza -la --icons", icon: "list", desc: "Modern replacement for ls." },
  { name: "zoxide", label: "zoxide", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "zoxide --help", icon: "navigation", desc: "Smarter cd command that learns your directories." },
  { name: "starship", label: "Starship", category: "Dev Infra", source: "pacman", repo: "extra", kind: "cli", mode: "terminal", cmd: "starship --help", icon: "chevron-right", desc: "Minimal, fast, customizable shell prompt." },
];
