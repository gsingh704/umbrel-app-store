const state = {
  view: "launcher",
  health: null,
  templates: [],
  workspaces: [],
  filter: "all",
  activeWorkspaceId: null,
  activeWorkspace: null,
  visPackages: [],
  modalTemplateId: null,
  logSource: null,
  pollTimer: null,
};

const $ = (id) => document.getElementById(id);

function escapeHtml(s = "") {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function toast(msg, ms = 2600) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add("hidden"), ms);
}

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(opts.headers || {}) },
    ...opts,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

function setView(view) {
  state.view = view;
  document.querySelectorAll(".nav-item").forEach((b) => b.classList.toggle("active", b.dataset.view === view));
  document.querySelectorAll(".view").forEach((v) => v.classList.toggle("active", v.id === `view-${view}`));
  if (view === "editor") {
    renderEditorWorkspaceSelect();
    if (!state.activeWorkspaceId && state.workspaces.length) {
      openWorkspaceInEditor(state.workspaces[0].id);
    } else if (!state.workspaces.length) {
      $("editorEmpty").classList.remove("hidden");
      $("editorWorkspacePanel").classList.add("hidden");
    }
  }
}

async function refreshAll() {
  const [health, templates, workspaces] = await Promise.all([
    api("/api/health"),
    api(`/api/templates?q=${encodeURIComponent($("storeSearch").value || "")}&category=${encodeURIComponent(state.filter)}`),
    api("/api/workspaces"),
  ]);
  state.health = health;
  state.templates = templates;
  state.workspaces = workspaces;

  const pill = $("modePill");
  pill.classList.toggle("live", !health.mockMode);
  $("modeText").textContent = health.mockMode ? "Mock Docker" : "Live Docker";
  $("navWorkspaceCount").textContent = health.workspaceCount;
  $("navTemplateCount").textContent = health.templateCount;
  $("statRunning").textContent = `${health.runningCount} running`;
  $("statTotal").textContent = `${health.workspaceCount} workspace${health.workspaceCount === 1 ? "" : "s"}`;

  renderWorkspaces();
  renderTemplates();
  renderEditorWorkspaceSelect();

  if (state.activeWorkspaceId) {
    const latest = workspaces.find((w) => w.id === state.activeWorkspaceId);
    if (latest) {
      setStatusChip($("editorStatusChip"), latest.status);
    }
  }
}

function setStatusChip(el, status) {
  el.textContent = status || "stopped";
  el.className = `status-chip status-${status || "stopped"}`;
}

function renderWorkspaces() {
  const grid = $("workspacesGrid");
  if (!state.workspaces.length) {
    grid.innerHTML = `
      <div class="empty-card">
        <h2>No workspaces yet</h2>
        <p>Launch your first <strong>Arch Linux Dev</strong> container — edit its Dockerfile visually and rebuild in one click.</p>
        <button class="btn btn-primary" onclick="openCreateModal('arch-dev')">Launch arch-dev</button>
      </div>`;
    return;
  }

  grid.innerHTML = state.workspaces.map((ws) => {
    const isRunning = ws.status === "running";
    const distroClass = `tag-${escapeHtml(ws.distro || "arch")}`;
    return `
      <article class="card">
        <div class="card-top">
          <div>
            <h3 class="card-title">${escapeHtml(ws.name)}</h3>
            <div class="card-meta" style="margin-top:6px">
              <span class="tag ${distroClass}">${escapeHtml(ws.distro)}</span>
              <span class="tag">:${ws.port}</span>
              <span class="tag">${ws.sharedHome ? "/Home/Dev shared" : "isolated home"}</span>
            </div>
          </div>
          <span class="status-chip status-${escapeHtml(ws.status)}">${escapeHtml(ws.status)}</span>
        </div>
        <div class="card-meta">
          <span>template: <code>${escapeHtml(ws.templateId)}</code></span>
        </div>
        <div class="card-actions">
          ${isRunning
            ? `<button class="btn btn-ghost btn-sm" onclick="wsAction('${ws.id}','stop')">Stop</button>`
            : `<button class="btn btn-primary btn-sm" onclick="wsAction('${ws.id}','start')">Start</button>`}
          <button class="btn btn-secondary btn-sm" onclick="openWorkspaceInEditor('${ws.id}')">Edit</button>
          <button class="btn btn-ghost btn-sm" onclick="wsAction('${ws.id}','rebuild')">Rebuild</button>
          <button class="btn btn-danger btn-sm" onclick="deleteWorkspace('${ws.id}','${escapeHtml(ws.name)}')">Delete</button>
        </div>
      </article>`;
  }).join("");
}

function renderTemplates() {
  const grid = $("templatesGrid");
  if (!state.templates.length) {
    grid.innerHTML = `<div class="empty-card"><h2>No matching templates</h2><p>Try clearing your search or switching distro filters.</p></div>`;
    return;
  }
  grid.innerHTML = state.templates.map((t) => {
    const pkgs = (t.packages || []).slice(0, 7).map((p) => `<span class="tag">${escapeHtml(p)}</span>`).join("");
    const extra = (t.packages || []).length > 7 ? `<span class="tag">+${t.packages.length - 7} more</span>` : "";
    const distroClass = `tag-${escapeHtml(t.distro || "arch")}`;
    return `
      <article class="card ${t.featured ? "card-featured" : ""}">
        <div class="card-top">
          <div>
            <h3 class="card-title">${escapeHtml(t.name)}</h3>
            <p class="card-desc">${escapeHtml(t.tagline)}</p>
          </div>
          <span class="tag ${distroClass}">${escapeHtml(t.distro)}</span>
        </div>
        <div class="card-meta">
          <span>base: <code>${escapeHtml(t.baseImage)}</code></span>
          <span>•</span>
          <span>port ${t.defaultPort}</span>
        </div>
        <div class="card-meta">${pkgs}${extra}</div>
        <div class="card-actions">
          <button class="btn btn-primary btn-sm" onclick="openCreateModal('${t.id}')">Create Workspace</button>
        </div>
      </article>`;
  }).join("");
}

function renderEditorWorkspaceSelect() {
  const sel = $("editorWorkspaceSelect");
  if (!state.workspaces.length) {
    sel.innerHTML = `<option value="">No workspaces</option>`;
    return;
  }
  sel.innerHTML = state.workspaces.map((w) =>
    `<option value="${escapeHtml(w.id)}" ${w.id === state.activeWorkspaceId ? "selected" : ""}>${escapeHtml(w.name)} (${escapeHtml(w.distro)})</option>`
  ).join("");
}

async function openCreateModal(templateId) {
  const tpl = state.templates.find((t) => t.id === templateId) || (await api(`/api/templates/${templateId}`));
  state.modalTemplateId = templateId;
  $("modalTitle").textContent = `New ${tpl.name}`;
  $("modalSubtitle").textContent = `Forks ${tpl.baseImage} Dockerfile + compose.yaml into a new editable workspace.`;
  $("modalName").value = `${templateId}-${state.workspaces.length + 1}`;
  $("modalPort").value = "";
  $("modalPort").placeholder = String(tpl.defaultPort || 7701);
  $("modalSharedHome").checked = true;
  $("modalBuildNow").checked = true;
  $("createModal").classList.remove("hidden");
  $("modalName").focus();
}

function closeCreateModal() {
  $("createModal").classList.add("hidden");
}

async function confirmCreateWorkspace() {
  const name = $("modalName").value.trim() || `${state.modalTemplateId}-box`;
  const portVal = parseInt($("modalPort").value, 10);
  const sharedHome = $("modalSharedHome").checked;
  const buildNow = $("modalBuildNow").checked;

  try {
    const detail = await api("/api/workspaces", {
      method: "POST",
      body: JSON.stringify({
        name,
        templateId: state.modalTemplateId,
        port: Number.isFinite(portVal) ? portVal : 0,
        sharedHome,
      }),
    });
    closeCreateModal();
    toast(`Created workspace "${detail.name}"`);
    await refreshAll();
    await openWorkspaceInEditor(detail.id);
    if (buildNow) {
      await wsAction(detail.id, "rebuild");
    }
  } catch (err) {
    toast(`Error: ${err.message}`);
  }
}

async function openWorkspaceInEditor(id) {
  const detail = await api(`/api/workspaces/${id}`);
  state.activeWorkspaceId = detail.id;
  state.activeWorkspace = detail;

  $("editorEmpty").classList.add("hidden");
  $("editorWorkspacePanel").classList.remove("hidden");
  $("codeDockerfile").value = detail.files.dockerfile || "";
  $("codeCompose").value = detail.files.compose || "";
  $("codeEnv").value = detail.files.env || "";
  setStatusChip($("editorStatusChip"), detail.status);

  parseDockerfileIntoVisual(detail.files.dockerfile || "", detail);
  setView("editor");
  connectLogs(detail.id);
  runLint();
}

function parseDockerfileIntoVisual(df, ws) {
  const fromMatch = df.match(/^FROM\s+(\S+)/im);
  const base = fromMatch ? fromMatch[1] : "archlinux:latest";
  const baseSel = $("visBaseImage");
  if (![...baseSel.options].some((o) => o.value === base)) {
    baseSel.add(new Option(base, base));
  }
  baseSel.value = base;
  $("visPort").value = ws.port || 7701;
  $("visSharedHome").checked = !!ws.sharedHome;
  $("visShell").value = df.includes("ttyd") ? "ttyd" : "bash";

  const isArch = base.toLowerCase().includes("arch");
  $("visPkgManager").textContent = isArch ? "pacman" : "apt";

  const pkgs = [];
  if (isArch) {
    const m = df.match(/pacman\s+-S\s+(?:--noconfirm\s+|--needed\s+)+([\s\S]*?)&&/);
    if (m) {
      m[1].replace(/\\/g, " ").split(/\s+/).filter(Boolean).forEach((p) => {
        if (!p.startsWith("-")) pkgs.push(p);
      });
    }
  } else {
    const m = df.match(/apt-get\s+install\s+(?:-y\s+|--no-install-recommends\s+)+([\s\S]*?)&&/);
    if (m) {
      m[1].replace(/\\/g, " ").split(/\s+/).filter(Boolean).forEach((p) => {
        if (!p.startsWith("-")) pkgs.push(p);
      });
    }
  }
  state.visPackages = pkgs.length ? [...new Set(pkgs)] : (isArch ? ["base-devel", "git", "curl", "tmux", "ttyd"] : ["git", "curl", "tmux"]);
  renderVisPackages();
}

function renderVisPackages() {
  $("visPkgList").innerHTML = state.visPackages.map((p, i) =>
    `<span class="pkg-chip">${escapeHtml(p)} <button type="button" onclick="removeVisPkg(${i})">×</button></span>`
  ).join("");
}

function addVisPkg(pkg) {
  const clean = pkg.trim();
  if (!clean || state.visPackages.includes(clean)) return;
  state.visPackages.push(clean);
  renderVisPackages();
}

function removeVisPkg(i) {
  state.visPackages.splice(i, 1);
  renderVisPackages();
}

function generateDockerfileFromVisual() {
  const base = $("visBaseImage").value;
  const port = parseInt($("visPort").value, 10) || 7701;
  const shell = $("visShell").value;
  const isArch = base.toLowerCase().includes("arch");
  const pkgs = state.visPackages.length ? state.visPackages : ["git", "curl", "tmux"];
  const formattedPkgs = pkgs.map((p) => `      ${p}`).join(" \\\n");

  const cmd = shell === "ttyd"
    ? `CMD ["ttyd", "-W", "-p", "${port}", "-t", "titleFixed=DevDeck", "-t", "fontSize=15", "/bin/bash"]`
    : `CMD ["/bin/bash"]`;

  let df = "";
  if (isArch) {
    df = `FROM ${base}

ENV HOME=/home/coder \\
    TERM=xterm-256color \\
    LANG=C.UTF-8

RUN pacman -Syu --noconfirm && \\
    pacman -S --noconfirm --needed \\
${formattedPkgs} && \\
    pacman -Scc --noconfirm && \\
    groupadd -g 1000 coder && \\
    useradd -m -u 1000 -g 1000 -s /bin/bash coder && \\
    echo "coder ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/coder

USER 1000:1000
WORKDIR /home/coder

EXPOSE ${port}

${cmd}
`;
  } else {
    df = `FROM ${base}

ENV DEBIAN_FRONTEND=noninteractive \\
    HOME=/home/coder \\
    TERM=xterm-256color \\
    LANG=C.UTF-8

RUN apt-get update && apt-get install -y --no-install-recommends \\
${formattedPkgs} && \\
    rm -rf /var/lib/apt/lists/* && \\
    (groupadd -g 1000 coder 2>/dev/null || true) && \\
    (useradd -m -u 1000 -g 1000 -s /bin/bash coder 2>/dev/null || true)

USER 1000:1000
WORKDIR /home/coder

EXPOSE ${port}

${cmd}
`;
  }

  $("codeDockerfile").value = df;
  $("visPkgManager").textContent = isArch ? "pacman" : "apt";
  runLint();
  switchEditorTab("dockerfile");
  toast("Generated Dockerfile from Visual Builder");
}

function switchEditorTab(tab) {
  document.querySelectorAll(".tab").forEach((t) => t.classList.toggle("active", t.dataset.tab === tab));
  document.querySelectorAll(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === `tab-${tab}`));
}

async function saveActiveWorkspace() {
  if (!state.activeWorkspaceId) return null;
  const payload = {
    port: parseInt($("visPort").value, 10) || state.activeWorkspace.port,
    sharedHome: $("visSharedHome").checked,
    files: {
      dockerfile: $("codeDockerfile").value,
      compose: $("codeCompose").value,
      env: $("codeEnv").value,
    },
  };
  const updated = await api(`/api/workspaces/${state.activeWorkspaceId}`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
  state.activeWorkspace = updated;
  toast("Saved Dockerfile, compose.yaml & .env");
  runLint();
  await refreshAll();
  return updated;
}

async function wsAction(id, action) {
  try {
    await api(`/api/workspaces/${id}/${action}`, { method: "POST" });
    if (action === "rebuild") {
      toast("Build started — streaming logs");
      if (state.activeWorkspaceId === id) {
        $("logDrawer").classList.remove("hidden");
        connectLogs(id);
      }
    } else {
      toast(`Workspace ${action === "start" ? "started" : "stopped"}`);
    }
    await refreshAll();
  } catch (err) {
    toast(`Error: ${err.message}`);
  }
}

async function deleteWorkspace(id, name) {
  if (!confirm(`Delete workspace "${name}"? This removes its Dockerfile and compose files.`)) return;
  try {
    await api(`/api/workspaces/${id}`, { method: "DELETE" });
    if (state.activeWorkspaceId === id) {
      state.activeWorkspaceId = null;
      state.activeWorkspace = null;
      disconnectLogs();
    }
    toast(`Deleted "${name}"`);
    await refreshAll();
  } catch (err) {
    toast(`Error: ${err.message}`);
  }
}

async function runLint() {
  try {
    const tips = await api("/api/lint", {
      method: "POST",
      body: JSON.stringify({ dockerfile: $("codeDockerfile").value }),
    });
    $("lintBar").innerHTML = tips.map((t) =>
      `<div class="lint-tip ${t.level}">${escapeHtml(t.message)}</div>`
    ).join("");
  } catch { /* ignore */ }
}

function connectLogs(id) {
  disconnectLogs();
  const body = $("logBody");
  body.textContent = "";
  const es = new EventSource(`/api/workspaces/${id}/logs`);
  state.logSource = es;
  es.onmessage = (ev) => {
    body.textContent += ev.data + "\n";
    body.scrollTop = body.scrollHeight;
  };
}

function disconnectLogs() {
  if (state.logSource) {
    state.logSource.close();
    state.logSource = null;
  }
}

// Wire events
document.querySelectorAll(".nav-item").forEach((b) =>
  b.addEventListener("click", () => setView(b.dataset.view))
);
document.querySelectorAll(".tab").forEach((t) =>
  t.addEventListener("click", () => switchEditorTab(t.dataset.tab))
);
document.querySelectorAll("#storeFilters .pill").forEach((p) =>
  p.addEventListener("click", () => {
    state.filter = p.dataset.filter;
    document.querySelectorAll("#storeFilters .pill").forEach((x) => x.classList.toggle("active", x === p));
    refreshAll();
  })
);
$("storeSearch").addEventListener("input", () => {
  clearTimeout($("storeSearch")._t);
  $("storeSearch")._t = setTimeout(refreshAll, 150);
});
$("btnRefreshWorkspaces").addEventListener("click", refreshAll);
$("btnQuickArch").addEventListener("click", () => openCreateModal("arch-dev"));
$("btnEditorLaunchArch").addEventListener("click", () => openCreateModal("arch-dev"));
$("btnCloseModal").addEventListener("click", closeCreateModal);
$("btnCancelModal").addEventListener("click", closeCreateModal);
$("btnConfirmCreate").addEventListener("click", confirmCreateWorkspace);
$("editorWorkspaceSelect").addEventListener("change", (e) => {
  if (e.target.value) openWorkspaceInEditor(e.target.value);
});
$("btnAddPkg").addEventListener("click", () => {
  addVisPkg($("visPkgInput").value);
  $("visPkgInput").value = "";
});
$("visPkgInput").addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    addVisPkg($("visPkgInput").value);
    $("visPkgInput").value = "";
  }
});
document.querySelectorAll(".mini-chip").forEach((c) =>
  c.addEventListener("click", () => addVisPkg(c.dataset.pkg))
);
$("visBaseImage").addEventListener("change", () => {
  $("visPkgManager").textContent = $("visBaseImage").value.includes("arch") ? "pacman" : "apt";
});
$("btnApplyVisual").addEventListener("click", generateDockerfileFromVisual);
$("btnSaveWorkspace").addEventListener("click", saveActiveWorkspace);
$("btnSaveAndRebuild").addEventListener("click", async () => {
  const updated = await saveActiveWorkspace();
  if (updated) await wsAction(updated.id, "rebuild");
});
$("btnCopyDockerfile").addEventListener("click", async () => {
  await navigator.clipboard.writeText($("codeDockerfile").value);
  toast("Dockerfile copied to clipboard");
});
$("btnToggleLogs").addEventListener("click", () => $("logDrawer").classList.toggle("hidden"));
$("btnCloseLogs").addEventListener("click", () => $("logDrawer").classList.add("hidden"));
$("btnClearLogs").addEventListener("click", () => { $("logBody").textContent = ""; });
$("codeDockerfile").addEventListener("input", () => {
  clearTimeout($("codeDockerfile")._t);
  $("codeDockerfile")._t = setTimeout(runLint, 300);
});

// Init + lightweight status polling for async mock/real builds
refreshAll().catch((err) => toast(`Failed to connect: ${err.message}`));
state.pollTimer = setInterval(() => {
  if (state.workspaces.some((w) => w.status === "building")) refreshAll();
}, 1200);
