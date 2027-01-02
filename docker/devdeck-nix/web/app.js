
function normalizeLoadedConfig(cfg) {
  if (!cfg) return cfg;
  if (Array.isArray(cfg.nixPackages)) {
    cfg.pacmanPackages = [...cfg.nixPackages];
  } else if (!Array.isArray(cfg.pacmanPackages)) {
    cfg.pacmanPackages = [];
  }
  cfg.aurPackages = [];
  if (cfg.channel) cfg.baseImage = cfg.channel;
  if (typeof cfg.allowUnfree === "boolean") cfg.useChaoticAur = cfg.allowUnfree;
  return cfg;
}

function serializeConfigForApi(cfg) {
  const out = JSON.parse(JSON.stringify(cfg || {}));
  out.nixPackages = Array.isArray(out.pacmanPackages) ? out.pacmanPackages : (out.nixPackages || []);
  out.channel = out.baseImage || out.channel || "github:NixOS/nixpkgs/nixpkgs-unstable";
  out.allowUnfree = typeof out.useChaoticAur === "boolean" ? out.useChaoticAur : true;
  return out;
}

const state = {
  view: "home",
  health: null,
  system: null,
  draftConfig: null,
  manualEdit: false,
  activePreviewFile: "flakeNix",
  storeMode: "curated",
  curatedCategory: "All",
  curatedKind: "all",
  pkgSource: "nixpkgs",
  pkgResults: [],
  generations: [],
  selectedApp: null,
  modalEnvVars: [],
  logSource: null,
  pollTimer: null,
  agyDaemonTimer: null,
};

// Map common Arch packages to authentic Lucide icon names
const APP_ICONS = {
  neovim: "file-pen-line",
  vim: "file-pen-line",
  nano: "file-text",
  tmux: "columns-2",
  git: "git-branch",
  lazygit: "git-graph",
  "lazygit-git": "git-graph",
  "github-cli": "git-pull-request",
  ttyd: "terminal",
  openssh: "shield",
  curl: "globe",
  wget: "download",
  ripgrep: "search",
  fd: "folder-search",
  fzf: "list-filter",
  jq: "braces",
  unzip: "archive",
  zip: "archive",
  "base-devel": "wrench",
  htop: "activity",
  btop: "activity",
  docker: "container",
  python: "code-2",
  nodejs: "hexagon",
  go: "cpu",
  rust: "cog",
  zsh: "square-terminal",
  fish: "square-terminal",
  "yay-bin": "package-plus",
  yay: "package-plus",
  adb: "smartphone",
  fastboot: "smartphone",
};

const APP_CMDS = {
  "antigravity-cli": "agy",
  neovim: "nvim",
  ripgrep: "rg",
  "github-cli": "gh",
  openssh: "ssh",
  "base-devel": "gcc --version",
  "lazygit-git": "lazygit",
  "yay-bin": "yay",
};

const $ = (id) => document.getElementById(id);

function renderIcons() {
  if (window.lucide && typeof window.lucide.createIcons === "function") {
    window.lucide.createIcons();
  }
}

function escapeHtml(s = "") {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function toast(msg, ms = 2300) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add("hidden"), ms);
}

async function api(path, opts = {}) {
  const url = path.startsWith("/") ? path.slice(1) : path;
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json", ...(opts.headers || {}) },
    ...opts,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

function setView(view) {
  state.view = view;
  document.querySelectorAll(".nav-pill").forEach((b) => b.classList.toggle("active", b.dataset.view === view));
  document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === `view-${view}`));
  if (view === "store") {
    renderCuratedCategories();
    renderCuratedGrid();
    if (!$("pkgResults").innerHTML.trim()) renderPkgEmpty();
    if (state.storeMode === "all") $("pkgSearchInput").focus();
  } else if (view === "dockerfile") {
    loadGenerations();
  }
}

async function loadSystem(resetDraft = true) {
  const [health, sys] = await Promise.all([
    api("/api/health"),
    api("/api/system"),
  ]);
  state.health = health;
  state.system = sys;
  if (resetDraft || !state.draftConfig) {
    state.draftConfig = structuredClone(normalizeLoadedConfig(sys.config));
    populateForm();
    $("previewDockerfile").value = state.activePreviewFile === "dockerfile" ? (sys.files.dockerfile || "") : (sys.files.flakeNix || "");
    $("previewCompose").value = sys.files.compose || "";
    $("previewEnv").value = sys.files.env || "";
  }
  renderChrome();
  renderHome();
  renderCuratedGrid();
  renderPkgResults();
  renderIcons();
}

function renderChrome() {
  const sys = state.system;
  const h = state.health;
  if (!sys) return;

  const badge = $("sysStatusBadge");
  badge.textContent = sys.status;
  badge.className = `status-badge status-${sys.status}`;

  const verBadge = $("appVersionBadge");
  if (verBadge) {
    if (h && h.version) {
      verBadge.textContent = `v${h.version}`;
      verBadge.classList.remove("hidden");
    } else {
      verBadge.classList.add("hidden");
    }
  }

  $("dirtyBadge").classList.toggle("hidden", !sys.dirty);

  const powerBtn = $("btnPower");
  powerBtn.innerHTML = `<i data-lucide="${sys.status === "running" ? "square" : "play"}"></i>`;
  powerBtn.title = sys.status === "running" ? "Stop workspace" : "Start workspace";

  const cancelBtn = $("btnCancelBuild");
  if (cancelBtn) cancelBtn.classList.toggle("hidden", sys.status !== "building");

  const note = $("engineNote");
  note.classList.toggle("live", h && !h.mockMode);
  $("engineText").textContent = h && !h.mockMode ? "nix self-contained" : "preview mode";

  const rebuildBtn = $("btnTopRebuild");
  if (sys.status === "building") {
    rebuildBtn.disabled = true;
    rebuildBtn.classList.remove("btn-done");
    rebuildBtn.innerHTML = `<i data-lucide="loader-2" class="spin"></i><span>Building…</span>`;
  } else if (state._justFinished) {
    rebuildBtn.disabled = false;
    rebuildBtn.classList.add("btn-done");
    rebuildBtn.innerHTML = `<i data-lucide="check"></i><span>Done</span>`;
  } else {
    rebuildBtn.disabled = false;
    rebuildBtn.classList.remove("btn-done");
    rebuildBtn.innerHTML = `<i data-lucide="hammer"></i><span>Rebuild</span>`;
  }

  const logBadge = $("logStatusBadge");
  if (logBadge) {
    if (sys.status === "building") {
      logBadge.textContent = "building…";
      logBadge.className = "status-badge status-building";
    } else if (sys.status === "error") {
      logBadge.textContent = "failed";
      logBadge.className = "status-badge status-error";
    } else if (sys.lastBuildAt) {
      const t = new Date(sys.lastBuildAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
      logBadge.textContent = `done · ${t}`;
      logBadge.className = "status-badge status-running";
    } else {
      logBadge.classList.add("hidden");
    }
  }
  renderIcons();
}

const PLUMBING_PKGS = new Set([
  "base-devel", "git", "curl", "wget", "ripgrep", "fd", "jq", "unzip", "zip", "openssh", "ca-certificates",
]);

const DEFAULT_LABELS = {
  ttyd: "Terminal",
  neovim: "Neovim",
  tmux: "Tmux",
  "antigravity-cli": "Antigravity CLI",
  antigravity: "Antigravity",
};

function isPinned(name, meta) {
  if (meta && typeof meta.pinned === "boolean") return meta.pinned;
  return !PLUMBING_PKGS.has(name);
}

function appLabel(name, meta) {
  return (meta && meta.label) || DEFAULT_LABELS[name] || name;
}

const BUNDLED_ICONS = new Set(["antigravity", "antigravity-cli", "bottom", "btop", "claude-code", "code-server", "dufs-bin", "filebrowser-bin", "gemini-cli", "gitea", "github-cli", "glances", "helix", "jupyterlab", "k9s", "lazydocker", "lazygit", "marimo", "micro", "miniserve", "neovim", "netdata", "openai-codex", "opencode", "sqlite-web", "syncthing", "ttyd", "uptime-kuma", "yazi", "zellij"]);
const ICON_ALIASES = {
  filebrowser: "filebrowser-bin",
  dufs: "dufs-bin",
  gh: "github-cli",
  jupyter: "jupyterlab",
};

function appIconHTML(name, fallbackLucide = "package") {
  const safe = escapeHtml(name);
  const luc = escapeHtml(fallbackLucide);
  const resolved = ICON_ALIASES[name] || name;
  if (!BUNDLED_ICONS.has(resolved)) {
    return `<i data-lucide="${luc}"></i>`;
  }
  return `<img class="app-logo" src="api/apps/${encodeURIComponent(resolved)}/icon?v=017" alt="${safe}" loading="lazy" onerror="this.onerror=null;this.style.display='none';this.nextElementSibling.style.display='inline-block'" /><i data-lucide="${luc}" style="display:none"></i>`;
}

function renderHome() {
  const c = state.draftConfig || state.system?.config;
  if (!c) return;
  $("homeTitle").textContent = c.name || "DevDeck Nix";

  const pac = c.pacmanPackages || [];
  const aur = c.aurPackages || [];
  const all = [
    ...pac.map((name) => ({ name, source: "pacman" })),
    ...aur.map((name) => ({ name, source: "aur" })),
  ];
  const pinned = all.filter((a) => isPinned(a.name, c.appMeta && c.appMeta[a.name]));
  const hidden = all.filter((a) => !isPinned(a.name, c.appMeta && c.appMeta[a.name]));
  const hiddenCount = hidden.length;

  const lastSync = state.system?.lastBuildAt
    ? `<span class="spec-chip">synced ${new Date(state.system.lastBuildAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}</span>`
    : "";
  const activeGen = state.system?.activeGeneration
    ? `<span class="spec-chip gen">${escapeHtml(state.system.activeGeneration)}</span>`
    : `<span class="spec-chip err">no generation built</span>`;
  $("homeSpecs").innerHTML = [
    `<span class="spec-chip">${escapeHtml(c.baseImage)}</span>`,
    `<span class="spec-chip">:${c.port}</span>`,
    `<span class="spec-chip">${escapeHtml(c.username)} (${c.uid}:${c.gid})</span>`,
    `<span class="spec-chip">${c.sharedHome ? "/Home/Dev shared" : "isolated home"}</span>`,
    activeGen,
    `<span class="spec-chip">${pinned.length} apps · ${hiddenCount} system pkgs</span>`,
    lastSync,
  ].filter(Boolean).join("");

  const errBanner = $("homeErrorBanner");
  if (errBanner) {
    const showErr = state.system?.status === "error" && !!state.system?.lastError;
    errBanner.classList.toggle("hidden", !showErr);
    if (showErr) $("homeErrorDetail").textContent = state.system.lastError;
  }

  const catalogMap = new Map((window.DEVDECK_CATALOG || []).map((x) => [x.name, x]));
  $("appGrid").innerHTML = pinned.map((app) => {
    const cat = catalogMap.get(app.name);
    const icon = APP_ICONS[app.name] || (cat && cat.icon) || "package";
    const meta = (c.appMeta && c.appMeta[app.name]) || {};
    const label = appLabel(app.name, meta.label ? meta : (cat ? { label: cat.label } : {}));
    const isGUI = meta.mode === "gui" || (!meta.mode && (app.name === "antigravity" || (cat && cat.mode === "gui")));
    const badges = [];
    if (meta.mode === "web" && meta.port) badges.push(`<span class="tile-badge port">:${meta.port}</span>`);
    else if (isGUI) badges.push(`<span class="tile-badge gui">gui</span>`);
    if (meta.options && meta.options.remoteControl) badges.push(`<span class="tile-badge remote" title="Remote Control enabled">remote</span>`);
    if (meta.options && meta.options.dangerouslySkipPermissions) badges.push(`<span class="tile-badge yolo" title="Skip dangerous permissions enabled">yolo</span>`);
    const badge = badges.length ? `<div class="tile-badges">${badges.join("")}</div>` : "";
    const href = `apps/${encodeURIComponent(app.name)}`;
    return `
      <div class="app-tile-wrap">
        <a class="app-tile ${app.source === "aur" ? "aur" : ""}" href="${href}" target="_blank" rel="noopener" title="Open ${escapeHtml(label)} in new tab">
          <div class="tile-icon">${appIconHTML(app.name, icon)}</div>
          <span class="tile-label">${escapeHtml(label)}</span>
          ${badge}
        </a>
        <button class="tile-gear" type="button" title="Configure ${escapeHtml(label)}" onclick="openAppModal('${escapeHtml(app.name)}','${app.source}')">
          <i data-lucide="settings-2"></i>
        </button>
      </div>`;
  }).join("") + `
    <div class="app-tile-wrap">
      <button class="app-tile add" type="button" onclick="setView('store')">
        <div class="tile-icon"><i data-lucide="plus"></i></div>
        <span class="tile-label">App Store</span>
      </button>
    </div>`;

  const hiddenSection = $("hiddenToolsSection");
  if (hiddenSection) {
    hiddenSection.classList.toggle("hidden", hidden.length === 0);
    $("hiddenToolsTitle").textContent = `Other installed CLI tools (${hidden.length})`;
    $("hiddenToolsGrid").innerHTML = hidden.map((app) => {
      const cat = catalogMap.get(app.name);
      const icon = APP_ICONS[app.name] || (cat && cat.icon) || "terminal";
      const meta = (c.appMeta && c.appMeta[app.name]) || {};
      const label = appLabel(app.name, meta.label ? meta : (cat ? { label: cat.label } : {}));
      const href = `apps/${encodeURIComponent(app.name)}`;
      const srcTag = app.source === "aur" ? `<span class="repo-tag aur">aur</span>` : "";
      return `
        <div class="hidden-tool-wrap">
          <a class="hidden-tool-chip" href="${href}" target="_blank" rel="noopener" title="Open ${escapeHtml(label)} in new tab">
            <span class="hidden-tool-icon">${appIconHTML(app.name, icon)}</span>
            <span class="hidden-tool-name">${escapeHtml(label)}</span>
            ${srcTag}
          </a>
          <button class="hidden-tool-gear" type="button" title="Configure or pin ${escapeHtml(label)}" onclick="openAppModal('${escapeHtml(app.name)}','${app.source}')">
            <i data-lucide="settings-2"></i>
          </button>
        </div>`;
    }).join("");
  }
  renderIcons();
}

function isAgyApp(name, cmd) {
  if ((name || "").toLowerCase() === "antigravity-cli") return true;
  const first = (cmd || "").trim().split(/\s+/)[0] || "";
  const base = first.split("/").pop();
  return base === "agy";
}

function renderModalEnvRows() {
  const list = state.modalEnvVars || [];
  $("appModalEnvList").innerHTML = list.map((ev, i) => `
    <div class="env-row">
      <input class="input mono" placeholder="KEY" value="${escapeHtml(ev.key)}" oninput="updateModalEnv(${i},'key',this.value)" />
      <input class="input mono" placeholder="value" value="${escapeHtml(ev.value)}" oninput="updateModalEnv(${i},'value',this.value)" />
      <button class="icon-btn danger" type="button" title="Remove" onclick="removeModalEnv(${i})"><i data-lucide="x"></i></button>
    </div>`).join("");
  renderIcons();
}

function updateModalEnv(i, k, v) { state.modalEnvVars[i][k] = v; }
function removeModalEnv(i) { state.modalEnvVars.splice(i, 1); renderModalEnvRows(); }

function renderAgyDaemonStatus(st) {
  const badge = $("agyDaemonBadge");
  const meta = $("agyDaemonMeta");
  if (!badge || !meta || !st) return;
  const rawState = st.state || "stopped";
  const labelMap = {
    active: "active",
    stopped: "stopped",
    not_signed_in: "not signed in",
    missing: "agy missing",
  };
  badge.className = `daemon-badge ${rawState}`;
  badge.textContent = labelMap[rawState] || rawState;
  const parts = [];
  if (st.state === "active" && st.activeName) parts.push(`Running as ${st.activeName}`);
  else if (st.message) parts.push(st.message);
  if (st.account) parts.push(st.account);
  if (st.lastError) parts.push(`Last error: ${st.lastError}`);
  meta.textContent = parts.join(" · ");
}

async function refreshAgyDaemonStatus() {
  try {
    const st = await api("/api/agy/daemon/status");
    renderAgyDaemonStatus(st);
  } catch (err) {
    renderAgyDaemonStatus({ state: "stopped", message: `Status check failed: ${err.message}` });
  }
}

function stopAgyDaemonPolling() {
  if (state.agyDaemonTimer) {
    clearInterval(state.agyDaemonTimer);
    state.agyDaemonTimer = null;
  }
}

function startAgyDaemonPolling() {
  stopAgyDaemonPolling();
  refreshAgyDaemonStatus();
  state.agyDaemonTimer = setInterval(refreshAgyDaemonStatus, 4000);
}

async function agyDaemonAction(action) {
  const name = $("agyDaemonName").value.trim() || "devdeck-nix-agy";
  const btns = [$("btnAgyDaemonStart"), $("btnAgyDaemonRestart"), $("btnAgyDaemonStop")];
  btns.forEach((b) => { if (b) b.disabled = true; });
  try {
    const res = await fetch(`api/agy/daemon/${action}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ instanceName: name }),
    });
    const data = await res.json().catch(() => ({}));
    if (data.status) renderAgyDaemonStatus(data.status);
    else if (data.state) renderAgyDaemonStatus(data);
    if (!res.ok) {
      toast(data.error || `Daemon ${action} failed`, 4000);
    } else {
      toast(action === "stop" ? "Remote Control daemon stopped" : `Remote Control daemon ${action === "restart" ? "restarted" : "started"} as ${name}`);
    }
  } catch (err) {
    toast(`Daemon ${action} failed: ${err.message}`, 4000);
  } finally {
    btns.forEach((b) => { if (b) b.disabled = false; });
    refreshAgyDaemonStatus();
  }
}

function syncAgySectionVisibility() {
  if (!state.selectedApp) return;
  const show = isAgyApp(state.selectedApp.name, $("appModalCmdInput").value);
  $("appModalAgySection").classList.toggle("hidden", !show);
  if (show) startAgyDaemonPolling();
  else stopAgyDaemonPolling();
}

function openAppModal(name, source) {
  state.selectedApp = { name, source };
  const icon = APP_ICONS[name] || "package";
  const existing = (state.draftConfig.appMeta && state.draftConfig.appMeta[name]) || {};
  const opts = existing.options || {};
  const mode = existing.mode || (name === "ttyd" ? "web" : (name === "antigravity" ? "gui" : "terminal"));
  let cmd = existing.cmd || APP_CMDS[name] || name;
  if (name === "antigravity-cli" && cmd === "antigravity-cli") cmd = "agy";
  const port = existing.port || state.draftConfig.port || 7701;

  $("appModalIcon").innerHTML = appIconHTML(name, icon);
  $("appModalName").textContent = appLabel(name, existing);
  const tag = $("appModalSource");
  tag.textContent = source;
  tag.className = `repo-tag ${source === "aur" ? "aur" : ""}`;
  $("appModalMode").value = mode;
  $("appModalCmdInput").value = cmd;
  $("appModalPort").value = existing.port || (mode === "web" ? port : "");
  $("appModalPinned").checked = isPinned(name, existing);
  $("appModalPortWrap").classList.toggle("hidden", mode !== "web");

  $("appModalSkipPerms").checked = !!opts.dangerouslySkipPermissions;
  $("appModalRemoteControl").checked = !!opts.remoteControl;
  $("appModalToolPerm").value = opts.toolPermission || "";
  $("appModalNonWorkspace").value = opts.allowNonWorkspaceAccess || "";
  $("appModalArtifactPolicy").value = opts.artifactReviewPolicy || "";
  const daemonCfg = state.draftConfig.agyDaemon || {};
  $("agyDaemonEnabled").checked = !!daemonCfg.enabled;
  $("agyDaemonName").value = daemonCfg.instanceName || "devdeck-nix-agy";
  $("appModalExtraArgs").value = opts.extraArgs || "";
  state.modalEnvVars = (opts.envVars || []).map((ev) => ({ key: ev.key || "", value: ev.value || "" }));
  renderModalEnvRows();
  $("appModalAdvanced").open = !!(opts.extraArgs || state.modalEnvVars.length);
  syncAgySectionVisibility();

  const activeSet = new Set(state.health?.activeApps || []);
  $("btnRestartApp").classList.toggle("hidden", mode === "gui");
  $("btnAppLogs").classList.toggle("hidden", mode !== "web");
  $("btnRestartApp").title = activeSet.has(name)
    ? `Stop active ${name} session so next Open applies new settings`
    : `Restart ${name} session`;

  $("btnOpenAppNewTab").href = `apps/${encodeURIComponent(name)}`;
  $("appModal").classList.remove("hidden");
  renderIcons();
}

function closeAppModal() {
  stopAgyDaemonPolling();
  $("appModal").classList.add("hidden");
  state.selectedApp = null;
  state.modalEnvVars = [];
}

const CHANNEL_PRESETS = [
  "github:NixOS/nixpkgs/nixpkgs-unstable",
  "github:NixOS/nixpkgs/nixos-unstable",
  "github:NixOS/nixpkgs/nixos-26.05",
];

// Form <-> Live Preview
function populateForm() {
  const c = state.draftConfig;
  if (!c) return;
  const ch = c.baseImage || c.channel || "github:NixOS/nixpkgs/nixpkgs-unstable";
  $("cfgName").value = c.name || "DevDeck Nix";
  $("cfgBaseImage").value = ch;
  $("cfgChannelPreset").value = CHANNEL_PRESETS.includes(ch) ? ch : "custom";
  $("cfgPort").value = c.port || 7691;
  $("cfgWorkdir").value = c.workdir || "/home/coder";
  $("cfgSharedHome").checked = !!c.sharedHome;
  $("cfgChaoticAur").checked = c.useChaoticAur !== false;
  $("cfgUsername").value = c.username || "coder";
  $("cfgUID").value = c.uid || 1000;
  $("cfgGID").value = c.gid || 1000;
  $("cfgShell").value = c.shell || "/bin/bash";
  $("cfgTimezone").value = c.timezone || "UTC";
  $("cfgCustomNix").value = c.customNix || "";
  renderConfigPackages();
  renderEnvRows();
}

function readForm() {
  const c = state.draftConfig;
  if (!c) return;
  c.name = $("cfgName").value.trim() || "DevDeck Nix";
  c.baseImage = $("cfgBaseImage").value.trim() || "github:NixOS/nixpkgs/nixpkgs-unstable";
  c.port = parseInt($("cfgPort").value, 10) || 7691;
  c.workdir = $("cfgWorkdir").value.trim() || "/home/coder";
  c.sharedHome = $("cfgSharedHome").checked;
  c.useChaoticAur = $("cfgChaoticAur").checked;
  c.username = $("cfgUsername").value.trim() || "coder";
  c.uid = parseInt($("cfgUID").value, 10) || 1000;
  c.gid = parseInt($("cfgGID").value, 10) || 1000;
  c.shell = $("cfgShell").value;
  c.timezone = $("cfgTimezone").value.trim() || "UTC";
  c.customNix = $("cfgCustomNix").value;
}

async function loadGenerations() {
  const el = $("generationsList");
  if (!el) return;
  try {
    const data = await api("/api/system/generations");
    state.generations = data.generations || [];
    if (!state.generations.length) {
      el.innerHTML = `<div class="muted">No generations built yet. Click Rebuild to create the first generation.</div>`;
      return;
    }
    el.innerHTML = state.generations.map((g) => `
      <div class="gen-row ${g.active ? "active" : ""}">
        <span class="gen-name">${escapeHtml(g.name)}</span>
        ${g.active
          ? `<span class="gen-badge">active</span>`
          : `<button class="btn btn-ghost btn-sm" type="button" onclick="activateGeneration('${escapeHtml(g.name)}')">Activate</button>`}
      </div>`).join("");
  } catch (err) {
    el.innerHTML = `<div class="muted">Failed to load generations: ${escapeHtml(err.message)}</div>`;
  }
}

async function activateGeneration(name) {
  try {
    const res = await api("/api/system/rollback", {
      method: "POST",
      body: JSON.stringify({ generation: name }),
    });
    toast(`Switched active profile -> ${res.generation}`);
    await loadSystem(true);
    await loadGenerations();
  } catch (err) {
    toast(`Rollback failed: ${err.message}`, 4000);
  }
}

function renderConfigPackages() {
  const c = state.draftConfig;
  if (!c) return;
  const pac = c.pacmanPackages || [];
  const aur = c.aurPackages || [];
  $("edPacChips").innerHTML = pac.length
    ? pac.map((p, i) => `<span class="chip">${escapeHtml(p)}<button type="button" onclick="removeCfgPkg('pacman',${i})" aria-label="Remove"><i data-lucide="x"></i></button></span>`).join("")
    : `<span class="muted">none</span>`;
  renderIcons();
}

function addCfgPkg(source, raw) {
  if (!Array.isArray(state.draftConfig.pacmanPackages)) state.draftConfig.pacmanPackages = [];
  const list = state.draftConfig.pacmanPackages;
  raw.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean).forEach((p) => {
    if (!list.includes(p)) list.push(p);
  });
  renderConfigPackages();
  renderHome();
  schedulePreview();
}

async function removeCfgPkg(source, idx, autoSave = false) {
  if (!Array.isArray(state.draftConfig.pacmanPackages)) state.draftConfig.pacmanPackages = [];
  const list = state.draftConfig.pacmanPackages;
  const [removed] = list.splice(idx, 1);
  renderConfigPackages();
  renderHome();
  renderPkgResults();
  schedulePreview();
  if (autoSave) {
    await saveSystem();
    toast(`Removed ${removed} — rebuild to apply`);
  }
}

async function togglePkg(source, name, presetMeta = null) {
  if (!Array.isArray(state.draftConfig.pacmanPackages)) state.draftConfig.pacmanPackages = [];
  const list = source === "aur" ? state.draftConfig.aurPackages : state.draftConfig.pacmanPackages;
  const idx = list.indexOf(name);
  if (idx >= 0) {
    list.splice(idx, 1);
    toast(`Removed ${name} — click Rebuild to apply`);
  } else {
    list.push(name);
    if (presetMeta) {
      if (!state.draftConfig.appMeta) state.draftConfig.appMeta = {};
      state.draftConfig.appMeta[name] = {
        label: presetMeta.label || name,
        mode: presetMeta.mode || "terminal",
        cmd: presetMeta.cmd || name,
        port: presetMeta.port || 0,
        pinned: true,
      };
    }
    toast(`Added ${name} (${source}) — click Rebuild to apply`);
  }
  renderConfigPackages();
  renderHome();
  renderCuratedGrid();
  renderPkgResults();
  await saveSystem(true);
}

// Curated Marketplace (verified Dec 2026)
function setStoreMode(mode) {
  state.storeMode = mode;
  document.querySelectorAll("#storeModeSwitch .seg").forEach((b) => b.classList.toggle("active", b.dataset.mode === mode));
  $("curatedSection").classList.toggle("hidden", mode !== "curated");
  $("searchAllSection").classList.toggle("hidden", mode !== "all");
  if (mode === "all") {
    $("pkgSearchInput").focus();
  } else {
    renderCuratedCategories();
    renderCuratedGrid();
  }
}

function renderCuratedCategories() {
  const items = window.DEVDECK_CATALOG || [];
  const cats = ["All", ...new Set(items.map((x) => x.category))];
  $("curatedCategories").innerHTML = cats.map((cat) =>
    `<button class="cat-pill ${state.curatedCategory === cat ? "active" : ""}" onclick="pickCuratedCategory('${escapeHtml(cat)}')">${escapeHtml(cat)}</button>`
  ).join("");
}

function pickCuratedCategory(cat) {
  state.curatedCategory = cat;
  renderCuratedCategories();
  renderCuratedGrid();
}

function installCurated(name) {
  const item = (window.DEVDECK_CATALOG || []).find((x) => x.name === name);
  if (!item) return;
  togglePkg(item.source, item.name, item);
}

function renderCuratedGrid() {
  const grid = $("curatedGrid");
  if (!grid) return;
  const items = window.DEVDECK_CATALOG || [];
  const q = ($("curatedFilterInput")?.value || "").trim().toLowerCase();
  const pacSet = new Set(state.draftConfig?.pacmanPackages || []);
  const aurSet = new Set(state.draftConfig?.aurPackages || []);

  const filtered = items.filter((it) => {
    if (state.curatedCategory !== "All" && it.category !== state.curatedCategory) return false;
    if (state.curatedKind !== "all" && it.kind !== state.curatedKind) return false;
    if (q) {
      const hay = `${it.name} ${it.label} ${it.category} ${it.kind} ${it.desc} ${it.source}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });

  if (!filtered.length) {
    grid.innerHTML = `<div class="panel empty-cell" style="grid-column:1/-1">No curated tools match. Switch to <strong>Search All</strong> to query nixpkgs.</div>`;
    return;
  }

  grid.innerHTML = filtered.map((it) => {
    const installed = it.source === "aur" ? aurSet.has(it.name) : pacSet.has(it.name);
    return `
      <div class="mkt-card">
        <div class="mkt-top">
          <div class="mkt-id-row">
            <div class="mkt-icon">${appIconHTML(it.name, it.icon || "package")}</div>
            <div>
              <div class="mkt-title">${escapeHtml(it.label)}</div>
              <div class="mkt-pkg">${escapeHtml(it.name)}</div>
            </div>
          </div>
          <span class="kind-tag kind-${escapeHtml(it.kind)}">${escapeHtml(it.kind)}</span>
        </div>
        <p class="mkt-desc">${escapeHtml(it.desc)}</p>
        <div class="mkt-foot">
          <div class="mkt-tags">
            <span class="repo-tag ${it.source === "aur" ? "aur" : ""}">${escapeHtml(it.repo)}</span>
            ${it.port ? `<span class="pkg-ver">:${it.port}</span>` : ""}
          </div>
          <button class="btn ${installed ? "btn-added" : "btn-secondary"} btn-sm" onclick="installCurated('${escapeHtml(it.name)}')">
            <i data-lucide="${installed ? "check" : "download"}"></i>
            <span>${installed ? "Installed" : "Install"}</span>
          </button>
        </div>
      </div>`;
  }).join("");
  renderIcons();
}

function renderEnvRows() {
  const list = state.draftConfig?.envVars || [];
  $("envList").innerHTML = list.map((ev, i) => `
    <div class="env-row">
      <input class="input mono" placeholder="KEY" value="${escapeHtml(ev.key)}" oninput="updateEnv(${i},'key',this.value)" />
      <input class="input mono" placeholder="value" value="${escapeHtml(ev.value)}" oninput="updateEnv(${i},'value',this.value)" />
      <button class="icon-btn danger" title="Remove" onclick="removeEnv(${i})"><i data-lucide="x"></i></button>
    </div>`).join("");
  renderIcons();
}

function updateEnv(i, k, v) { state.draftConfig.envVars[i][k] = v; schedulePreview(); }
function removeEnv(i) { state.draftConfig.envVars.splice(i, 1); renderEnvRows(); schedulePreview(); }

function schedulePreview() {
  if (state.manualEdit) return;
  clearTimeout(schedulePreview._t);
  schedulePreview._t = setTimeout(updateLivePreview, 120);
}

async function updateLivePreview() {
  if (state.manualEdit || !state.draftConfig) return;
  try {
    const files = await api("/api/render", { method: "POST", body: JSON.stringify(serializeConfigForApi(state.draftConfig)) });
    if (state.system) state.system.files = files;
    $("previewDockerfile").value = state.activePreviewFile === "dockerfile" ? (files.dockerfile || "") : (files.flakeNix || "");
    $("previewCompose").value = files.compose || "";
    $("previewEnv").value = files.env || "";
    runLint();
  } catch { /* ignore */ }
}

function switchPreviewFile(file) {
  state.activePreviewFile = file;
  document.querySelectorAll(".ptab").forEach((t) => t.classList.toggle("active", t.dataset.file === file));
  const showMain = file === "flakeNix" || file === "dockerfile";
  $("previewDockerfile").classList.toggle("hidden", !showMain);
  $("previewCompose").classList.toggle("hidden", file !== "compose");
  $("previewEnv").classList.toggle("hidden", file !== "env");
  if (state.system?.files) {
    if (file === "flakeNix") $("previewDockerfile").value = state.system.files.flakeNix || "";
    else if (file === "dockerfile") $("previewDockerfile").value = state.system.files.dockerfile || "";
  }
}

async function saveSystem(silent = false) {
  readForm();
  const cfg = serializeConfigForApi(state.draftConfig);
  const payload = { config: cfg };
  if (state.manualEdit) {
    payload.files = {
      flakeNix: state.activePreviewFile === "flakeNix" ? $("previewDockerfile").value : (state.system?.files?.flakeNix || ""),
      dockerfile: state.activePreviewFile === "dockerfile" ? $("previewDockerfile").value : (state.system?.files?.dockerfile || ""),
      compose: $("previewCompose").value,
      env: $("previewEnv").value,
    };
  }
  const updated = await api("/api/system", { method: "PUT", body: JSON.stringify(payload) });
  state.system = updated;
  state.draftConfig = structuredClone(normalizeLoadedConfig(updated.config));
  if (state.activePreviewFile === "flakeNix") {
    $("previewDockerfile").value = updated.files.flakeNix || updated.files.dockerfile || "";
  } else {
    $("previewDockerfile").value = updated.files.dockerfile || "";
  }
  $("previewCompose").value = updated.files.compose || "";
  $("previewEnv").value = updated.files.env || "";
  renderChrome();
  renderHome();
  renderConfigPackages();
  renderCuratedGrid();
  renderPkgResults();
  if (!silent) toast("Saved flake.nix");
  return updated;
}

async function rebuildSystem() {
  const body = $("logBody");
  $("logSheet").classList.remove("hidden");
  body.textContent = "Starting rebuild…\n";
  try {
    await saveSystem(true);
    const sys = await api("/api/system/rebuild", { method: "POST" });
    state.system = sys;
    renderChrome();
    toast("Rebuilding DevDeck");
    connectLogs();
  } catch (err) {
    body.textContent += `ERROR: ${err.message}\n`;
    toast(`Rebuild failed: ${err.message}`);
  }
}

async function togglePower() {
  const act = state.system?.status === "running" ? "stop" : "start";
  const sys = await api(`/api/system/${act}`, { method: "POST" });
  state.system = sys;
  renderChrome();
  toast(act === "start" ? "Started" : "Stopped");
}

// App Store search (nixpkgs)
function renderPkgEmpty() {
  $("pkgResults").innerHTML = `<div class="empty-cell">Try searching: <code>neovim</code>, <code>lazygit</code>, <code>fzf</code>, <code>go</code>, <code>python3</code>, <code>btop</code>, <code>code-server</code></div>`;
}

async function searchPackages() {
  const q = $("pkgSearchInput").value.trim();
  if (q.length < 2) {
    state.pkgResults = [];
    $("pkgStatusLine").textContent = "Type at least 2 characters to search nixpkgs.";
    renderPkgEmpty();
    return;
  }
  $("pkgStatusLine").textContent = `Searching ${state.pkgSource} for "${q}"…`;
  try {
    const data = await api(`/api/packages/search?q=${encodeURIComponent(q)}&source=${encodeURIComponent(state.pkgSource)}`);
    state.pkgResults = data.results || [];
    const errNote = (data.errors || []).length ? ` (${data.errors.join("; ")})` : "";
    $("pkgStatusLine").textContent = `${state.pkgResults.length} results for "${q}"${errNote}`;
    renderPkgResults();
  } catch (err) {
    $("pkgStatusLine").textContent = `Search failed: ${err.message}`;
  }
}

function renderPkgResults() {
  const el = $("pkgResults");
  if (!state.pkgResults.length) return;
  const pacSet = new Set(state.draftConfig?.pacmanPackages || []);
  const aurSet = new Set(state.draftConfig?.aurPackages || []);
  el.innerHTML = state.pkgResults.map((p) => {
    const installed = p.source === "aur" ? aurSet.has(p.name) : pacSet.has(p.name);
    const votes = p.source === "aur" ? `<span class="pkg-votes">★ ${p.votes}</span>` : "";
    return `
      <div class="pkg-row">
        <div>
          <div class="pkg-row-head">
            <span class="pkg-name">${escapeHtml(p.name)}</span>
            <span class="repo-tag ${p.source === "aur" ? "aur" : ""}">${escapeHtml(p.repo)}</span>
            <span class="pkg-ver">${escapeHtml(p.version)}</span>
            ${votes}
          </div>
          <p class="pkg-desc">${escapeHtml(p.description || "No description")}</p>
        </div>
        <button class="btn ${installed ? "btn-added" : "btn-secondary"} btn-sm" onclick="togglePkg('${p.source}','${escapeHtml(p.name)}')">
          <i data-lucide="${installed ? "check" : "download"}"></i>
          <span>${installed ? "Installed" : "Install"}</span>
        </button>
      </div>`;
  }).join("");
  renderIcons();
}

async function runLint() {
  const bar = $("lintBar");
  if (bar) bar.innerHTML = "";
}

function connectLogs() {
  if (state.logSource) {
    state.logSource.close();
    state.logSource = null;
  }
  clearInterval(connectLogs._poll);
  const body = $("logBody");

  const renderLines = (lines) => {
    if (!lines || !lines.length) return;
    body.textContent = lines.join("\n") + "\n";
    body.scrollTop = body.scrollHeight;
  };

  // Snapshot polling works reliably even behind buffering reverse proxies (like code-server)
  const pollSnapshot = async () => {
    try {
      const snap = await api("/api/system/logs/snapshot");
      renderLines(snap.lines);
      const wasBuilding = state.system?.status === "building";
      if (state.system && (state.system.status !== snap.status || state.system.dirty !== snap.dirty)) {
        state.system.status = snap.status;
        state.system.dirty = snap.dirty;
        if (wasBuilding && snap.status === "running") {
          state.system.lastBuildAt = new Date().toISOString();
          state._justFinished = true;
          clearTimeout(state._doneTimer);
          state._doneTimer = setTimeout(() => { state._justFinished = false; renderChrome(); }, 2800);
          toast(state.health?.mockMode ? "Preview sync complete" : "Nix rebuild complete");
          loadGenerations();
          renderHome();
        } else if (wasBuilding && snap.status === "error") {
          toast("Rebuild failed — check logs");
        }
        renderChrome();
      }
      if (snap.status !== "building" && (snap.lines || []).length > 0) {
        clearInterval(connectLogs._poll);
      }
    } catch { /* fallback to SSE below */ }
  };
  pollSnapshot();
  connectLogs._poll = setInterval(pollSnapshot, 350);

  try {
    const es = new EventSource("api/system/logs");
    state.logSource = es;
    es.onmessage = (ev) => {
      if (body.textContent === "Starting rebuild…\n" || body.textContent === "No build output yet.") {
        body.textContent = "";
      }
      body.textContent += ev.data + "\n";
      body.scrollTop = body.scrollHeight;
    };
    es.onerror = () => { es.close(); };
  } catch { /* snapshot polling handles it */ }
}

// Events
document.querySelectorAll(".nav-pill").forEach((b) => b.addEventListener("click", () => setView(b.dataset.view)));
document.querySelectorAll(".ptab").forEach((t) => t.addEventListener("click", () => switchPreviewFile(t.dataset.file)));
document.querySelectorAll("#storeModeSwitch .seg").forEach((b) =>
  b.addEventListener("click", () => setStoreMode(b.dataset.mode))
);
document.querySelectorAll("#curatedKindFilters .seg").forEach((b) =>
  b.addEventListener("click", () => {
    state.curatedKind = b.dataset.kind;
    document.querySelectorAll("#curatedKindFilters .seg").forEach((x) => x.classList.toggle("active", x === b));
    renderCuratedGrid();
  })
);
$("curatedFilterInput").addEventListener("input", renderCuratedGrid);
document.querySelectorAll("#pkgSourceFilters .seg").forEach((b) =>
  b.addEventListener("click", () => {
    state.pkgSource = b.dataset.source;
    document.querySelectorAll("#pkgSourceFilters .seg").forEach((x) => x.classList.toggle("active", x === b));
    searchPackages();
  })
);
$("pkgSearchInput").addEventListener("input", () => {
  clearTimeout($("pkgSearchInput")._t);
  $("pkgSearchInput")._t = setTimeout(searchPackages, 260);
});
$("btnTopRebuild").addEventListener("click", rebuildSystem);
$("btnSaveAndRebuild").addEventListener("click", rebuildSystem);
$("btnSaveSystem").addEventListener("click", () => saveSystem(false));
$("btnPower").addEventListener("click", togglePower);
$("btnHomeOpenLogs").addEventListener("click", () => { $("logDrawerTitle").textContent = "Build & system logs"; $("logSheet").classList.remove("hidden"); connectLogs(); });
$("btnErrorLogs").addEventListener("click", () => { $("logDrawerTitle").textContent = "Build & system logs"; $("logSheet").classList.remove("hidden"); connectLogs(); });
$("btnErrorConfig").addEventListener("click", () => setView("dockerfile"));
$("btnRefreshGens").addEventListener("click", loadGenerations);
$("btnCancelBuild").addEventListener("click", async () => {
  try {
    const res = await api("/api/system/cancel", { method: "POST" });
    toast(res.canceled ? "Canceling Nix build…" : "No active build to cancel");
  } catch (err) {
    toast(`Cancel failed: ${err.message}`);
  }
});
$("btnAppLogs").addEventListener("click", async () => {
  if (!state.selectedApp) return;
  const { name } = state.selectedApp;
  try {
    const data = await api(`/api/apps/${encodeURIComponent(name)}/logs`);
    if (state.logSource) { state.logSource.close(); state.logSource = null; }
    clearInterval(connectLogs._poll);
    $("logDrawerTitle").textContent = `${name} runtime log`;
    $("logBody").textContent = data.log || `No log output yet for ${name}.`;
    $("logSheet").classList.remove("hidden");
  } catch (err) {
    toast(`Failed to load log: ${err.message}`);
  }
});
$("btnHomeEditDockerfile").addEventListener("click", () => setView("dockerfile"));
$("btnGoStore").addEventListener("click", () => setView("store"));
$("btnCloseLogs").addEventListener("click", () => $("logSheet").classList.add("hidden"));
$("btnClearLogs").addEventListener("click", () => { $("logBody").textContent = ""; });
$("btnCloseAppModal").addEventListener("click", closeAppModal);
$("btnAgyDaemonStart").addEventListener("click", () => agyDaemonAction("start"));
$("btnAgyDaemonRestart").addEventListener("click", () => agyDaemonAction("restart"));
$("btnAgyDaemonStop").addEventListener("click", () => agyDaemonAction("stop"));
$("appModalMode").addEventListener("change", (e) => {
  const isWeb = e.target.value === "web";
  $("appModalPortWrap").classList.toggle("hidden", !isWeb);
  $("btnRestartApp").classList.toggle("hidden", e.target.value === "gui");
  if (isWeb && !$("appModalPort").value) $("appModalPort").value = state.draftConfig.port || 7701;
});
$("appModalCmdInput").addEventListener("input", syncAgySectionVisibility);
$("btnAddAppEnv").addEventListener("click", () => {
  state.modalEnvVars.push({ key: "", value: "" });
  renderModalEnvRows();
});
$("btnRestartApp").addEventListener("click", async () => {
  if (!state.selectedApp) return;
  const { name } = state.selectedApp;
  try {
    const res = await api(`/api/apps/${encodeURIComponent(name)}/restart`, { method: "POST" });
    state.health = await api("/api/health").catch(() => state.health);
    toast(res.stopped ? `Stopped ${name} — click Open to relaunch with new settings` : `No active ${name} session — next Open uses new settings`);
  } catch (err) {
    toast(`Restart failed: ${err.message}`);
  }
});
$("btnSaveAppMeta").addEventListener("click", async () => {
  if (!state.selectedApp) return;
  const { name } = state.selectedApp;
  if (!state.draftConfig.appMeta) state.draftConfig.appMeta = {};
  const mode = $("appModalMode").value;
  let cmd = $("appModalCmdInput").value.trim() || APP_CMDS[name] || name;
  if (name === "antigravity-cli" && cmd === "antigravity-cli") cmd = "agy";
  const port = mode === "web" ? (parseInt($("appModalPort").value, 10) || state.draftConfig.port || 7701) : 0;
  const pinned = $("appModalPinned").checked;
  const existing = state.draftConfig.appMeta[name] || {};

  const options = {};
  if (isAgyApp(name, cmd)) {
    if ($("appModalSkipPerms").checked) options.dangerouslySkipPermissions = true;
    if ($("appModalRemoteControl").checked) options.remoteControl = true;
    const tp = $("appModalToolPerm").value;
    if (tp) options.toolPermission = tp;
    const nw = $("appModalNonWorkspace").value;
    if (nw) options.allowNonWorkspaceAccess = nw;
    const ap = $("appModalArtifactPolicy").value;
    if (ap) options.artifactReviewPolicy = ap;
    state.draftConfig.agyDaemon = {
      enabled: $("agyDaemonEnabled").checked,
      instanceName: $("agyDaemonName").value.trim() || "devdeck-nix-agy",
    };
  }
  const extraArgs = $("appModalExtraArgs").value.trim();
  if (extraArgs) options.extraArgs = extraArgs;
  const envVars = (state.modalEnvVars || [])
    .map((ev) => ({ key: (ev.key || "").trim(), value: ev.value || "" }))
    .filter((ev) => ev.key);
  if (envVars.length) options.envVars = envVars;

  const updatedMeta = { ...existing, mode, cmd, port, pinned };
  if (Object.keys(options).length > 0) updatedMeta.options = options;
  else delete updatedMeta.options;

  state.draftConfig.appMeta[name] = updatedMeta;
  const health = await api("/api/health").catch(() => state.health);
  const wasActive = (health?.activeApps || []).includes(name);
  await saveSystem(true);
  closeAppModal();
  if (wasActive && mode !== "gui") {
    toast(`Saved ${name} — open gear and click Restart to apply to active session`, 3600);
  } else {
    toast(mode === "web" ? `Configured ${name} on port :${port}` : `Saved ${name} launch settings`);
  }
});
$("btnRemoveApp").addEventListener("click", async () => {
  if (!state.selectedApp) return;
  const { name, source } = state.selectedApp;
  const list = source === "aur" ? state.draftConfig.aurPackages : state.draftConfig.pacmanPackages;
  const idx = list.indexOf(name);
  closeAppModal();
  if (idx >= 0) await removeCfgPkg(source, idx, true);
});
$("btnEdAddPac").addEventListener("click", () => { addCfgPkg("pacman", $("edPacInput").value); $("edPacInput").value = ""; });
$("edPacInput").addEventListener("keydown", (e) => {
  if (e.key === "Enter") { e.preventDefault(); addCfgPkg("pacman", $("edPacInput").value); $("edPacInput").value = ""; }
});
$("cfgChannelPreset").addEventListener("change", (e) => {
  if (e.target.value !== "custom") {
    $("cfgBaseImage").value = e.target.value;
    readForm();
    renderHome();
    schedulePreview();
  }
});
$("btnAddEnv").addEventListener("click", () => { state.draftConfig.envVars.push({ key: "", value: "" }); renderEnvRows(); });
$("btnResetDefaults").addEventListener("click", async () => {
  const def = await api("/api/defaults");
  def.pacmanPackages = state.draftConfig.pacmanPackages;
  def.aurPackages = state.draftConfig.aurPackages;
  state.draftConfig = normalizeLoadedConfig(def);
  populateForm();
  schedulePreview();
  toast("Reset settings to defaults (kept packages)");
});
[
  "cfgName", "cfgBaseImage", "cfgPort", "cfgWorkdir", "cfgSharedHome", "cfgChaoticAur",
  "cfgUsername", "cfgUID", "cfgGID", "cfgShell", "cfgTimezone", "cfgCustomNix",
].forEach((id) => {
  const el = $(id);
  const evt = el.type === "checkbox" || el.tagName === "SELECT" ? "change" : "input";
  el.addEventListener(evt, () => {
    if (id === "cfgBaseImage") {
      $("cfgChannelPreset").value = CHANNEL_PRESETS.includes(el.value.trim()) ? el.value.trim() : "custom";
    }
    readForm();
    renderHome();
    schedulePreview();
  });
});
$("chkManualEdit").addEventListener("change", (e) => {
  state.manualEdit = e.target.checked;
  ["previewDockerfile", "previewCompose", "previewEnv"].forEach((id) => { $(id).readOnly = !state.manualEdit; });
  if (!state.manualEdit) updateLivePreview();
});
$("btnCopyActiveFile").addEventListener("click", async () => {
  const map = { flakeNix: "previewDockerfile", dockerfile: "previewDockerfile", compose: "previewCompose", env: "previewEnv" };
  await navigator.clipboard.writeText($(map[state.activePreviewFile] || "previewDockerfile").value);
  toast(`Copied ${state.activePreviewFile === "flakeNix" ? "flake.nix" : state.activePreviewFile}`);
});
$("previewDockerfile").addEventListener("input", () => {
  clearTimeout($("previewDockerfile")._t);
  $("previewDockerfile")._t = setTimeout(runLint, 300);
});

renderIcons();
loadSystem(true).then(() => loadGenerations()).catch((err) => toast(`Connection error: ${err.message}`));
state.pollTimer = setInterval(() => {
  if (state.system?.status === "building") loadSystem(false);
}, 1000);


document.addEventListener("click", async (e) => {
  if (e.target.closest("#btnNixRollback")) {
    try {
      const res = await api("/api/system/rollback", { method: "POST" });
      toast(`Rolled back to ${res.generation}`);
      await loadSystem(true);
      await loadGenerations();
    } catch (err) {
      toast(`Rollback failed: ${err.message}`, 4000);
    }
  } else if (e.target.closest("#btnNixUpdateLock")) {
    try {
      $("logDrawerTitle").textContent = "Build & system logs";
      $("logSheet").classList.remove("hidden");
      await api("/api/system/update-lock", { method: "POST" });
      toast("Updating flake.lock…");
      connectLogs();
    } catch (err) {
      toast(`Update failed: ${err.message}`, 4000);
    }
  } else if (e.target.closest("#btnNixGC")) {
    try {
      $("logDrawerTitle").textContent = "Build & system logs";
      $("logSheet").classList.remove("hidden");
      await api("/api/system/gc", { method: "POST" });
      toast("Started Nix garbage collection");
      connectLogs();
    } catch (err) {
      toast(`GC failed: ${err.message}`, 4000);
    }
  }
});
