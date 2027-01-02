package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"devdeck/internal/agydaemon"
	"devdeck/internal/gui"
	"devdeck/internal/packages"
	"devdeck/internal/runner"
	"devdeck/internal/store"
	"devdeck/internal/terminal"
	"devdeck/internal/webproc"
)

//go:embed web/*
var webFS embed.FS

var appVersion = "0.2.13"

type LintTip struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

func main() {
	port := envOr("PORT", "7690")
	dataDir := envOr("DATA_DIR", "./data")
	mockEnv := strings.ToLower(strings.TrimSpace(os.Getenv("MOCK_DOCKER")))

	s, err := store.New(dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	logs := runner.NewLogHub()
	pkgClient := packages.NewClient()
	termMgr := terminal.NewManager()
	defer termMgr.StopAll()
	guiMgr := gui.NewManager()
	defer guiMgr.StopAll()
	webMgr := webproc.NewManager()
	defer webMgr.StopAll()
	agySup := agydaemon.New(s, logs)
	defer agySup.StopLoop()

	archOK := runner.DetectArch()
	useMock := !archOK
	switch mockEnv {
	case "1", "true", "yes":
		useMock = true
	case "0", "false", "no":
		useMock = !archOK
	}

	var r runner.Runner
	if useMock {
		r = runner.NewMockRunner(s, logs)
		log.Printf("DevDeck running in PREVIEW mode (pacman present: %v)", archOK)
	} else {
		r = runner.NewSelfRunner(s, logs)
		log.Printf("DevDeck running in SELF-CONTAINED Arch mode")
		// After an Umbrel container update, /usr is fresh — automatically reinstall any saved
		// pacman/Chaotic-AUR/AUR packages missing from the container so nothing feels wiped!
		go func() {
			autoSyncMissingPackages(s, r, logs)
			agySup.StartLoop()
		}()
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, req *http.Request) {
		sys, _ := s.Get()
		active := append(termMgr.ActiveNames(), webMgr.ActiveNames()...)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            true,
			"version":       appVersion,
			"mockMode":      r.IsMock(),
			"archHost":      archOK,
			"ttydAvailable": termMgr.Available(),
			"guiAvailable":  guiMgr.Available(),
			"status":        sys.Status,
			"dirty":         sys.Dirty,
			"activeApps":    active,
		})
	})

	mux.HandleFunc("GET /api/agy/daemon/status", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, agySup.Status(req.Context()))
	})

	mux.HandleFunc("POST /api/agy/daemon/start", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			InstanceName string `json:"instanceName"`
		}
		_ = json.NewDecoder(req.Body).Decode(&body)
		st, err := agySup.Start(req.Context(), body.InstanceName)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "status": st})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/agy/daemon/restart", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			InstanceName string `json:"instanceName"`
		}
		_ = json.NewDecoder(req.Body).Decode(&body)
		st, err := agySup.Restart(req.Context(), body.InstanceName)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "status": st})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/agy/daemon/stop", func(w http.ResponseWriter, req *http.Request) {
		st, err := agySup.Stop(req.Context())
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "status": st})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/apps/{name}/restart", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		if name == "" || strings.ContainsAny(name, "/\\..") {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid app name"))
			return
		}
		termStopped := termMgr.Stop(name)
		webStopped := webMgr.Stop(name)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"name":    name,
			"stopped": termStopped || webStopped,
		})
	})

	mux.HandleFunc("GET /api/system", func(w http.ResponseWriter, req *http.Request) {
		detail, err := s.Get()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("PUT /api/system", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Config store.ArchConfig `json:"config"`
			Files  *store.Files     `json:"files"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		detail, err := s.Save(body.Config, body.Files)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		agySup.Reconcile()
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("GET /api/defaults", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, store.DefaultConfig())
	})

	mux.HandleFunc("POST /api/render", func(w http.ResponseWriter, req *http.Request) {
		var cfg store.ArchConfig
		if err := json.NewDecoder(req.Body).Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, store.RenderFiles(cfg))
	})

	mux.HandleFunc("POST /api/system/rebuild", func(w http.ResponseWriter, req *http.Request) {
		if err := r.Rebuild(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		detail, _ := s.Get()
		writeJSON(w, http.StatusAccepted, detail)
	})

	mux.HandleFunc("POST /api/system/start", func(w http.ResponseWriter, req *http.Request) {
		if err := r.Start(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		detail, _ := s.Get()
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("POST /api/system/stop", func(w http.ResponseWriter, req *http.Request) {
		if err := r.Stop(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		detail, _ := s.Get()
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("GET /api/system/logs/snapshot", func(w http.ResponseWriter, req *http.Request) {
		sys, _ := s.Get()
		writeJSON(w, http.StatusOK, map[string]any{
			"status": sys.Status,
			"dirty":  sys.Dirty,
			"lines":  logs.Snapshot(),
		})
	})

	mux.HandleFunc("GET /api/system/logs", func(w http.ResponseWriter, req *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.Header().Set("Connection", "keep-alive")

		hist, ch, unsub := logs.Subscribe()
		defer unsub()
		for _, line := range hist {
			fmt.Fprintf(w, "data: %s\n\n", escapeSSE(line))
		}
		flusher.Flush()

		ctx := req.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case line, ok := <-ch:
				if !ok {
					return
				}
				fmt.Fprintf(w, "data: %s\n\n", escapeSSE(line))
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("GET /api/packages/search", func(w http.ResponseWriter, req *http.Request) {
		res := pkgClient.Search(req.Context(), req.URL.Query().Get("q"), req.URL.Query().Get("source"))
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /api/lint", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Dockerfile string `json:"dockerfile"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, lintDockerfile(body.Dockerfile))
	})

	// Real app icon resolver:
	// 1. Check installed Arch package icon files via `pacman -Ql <pkg>` (PNG/WebP/SVG in hicolor/pixmaps/opt)
	// 2. Fall back to bundled real PNG icons under web/icons/<name>.png
	mux.HandleFunc("GET /api/apps/{name}/icon", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		if name == "" || strings.ContainsAny(name, "/\\..") {
			http.NotFound(w, req)
			return
		}
		if p := findInstalledArchIcon(name); p != "" {
			http.ServeFile(w, req, p)
			return
		}
		// Serve bundled real PNG from ./web/icons (DEV_MODE) or embedded webFS
		iconFile := "icons/" + name + ".png"
		if devModeOn() {
			p := filepath.Join("web", iconFile)
			if fileExists(p) {
				http.ServeFile(w, req, p)
				return
			}
		}
		if sub, err := fs.Sub(webFS, "web"); err == nil {
			if data, err := fs.ReadFile(sub, iconFile); err == nil {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Cache-Control", "public, max-age=86400")
				_, _ = w.Write(data)
				return
			}
		}
		http.NotFound(w, req)
	})

	// Self-contained noVNC GUI desktop + zero-dependency WebSocket VNC bridge
	mux.HandleFunc("/gui", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Location", "gui/")
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/gui/websockify", func(w http.ResponseWriter, req *http.Request) {
		guiMgr.ServeWebsockify(w, req)
	})
	mux.HandleFunc("/gui/", func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/gui/" {
			if !guiMgr.Available() {
				guiMgr.ServeStatic(w, req)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>DevDeck Desktop</title><script>
const base = location.pathname.replace(/\/gui\/?$/, '').replace(/^\//, '');
const wsPath = (base ? base + '/' : '') + 'gui/websockify';
location.replace('vnc.html?autoconnect=1&resize=scale&path=' + encodeURIComponent(wsPath));
</script></head><body style="background:#0b0b0d;color:#f4f4f5;font-family:monospace;padding:24px">Opening desktop…</body></html>`)
			return
		}
		guiMgr.ServeStatic(w, req)
	})

	// Auto-starting native web app reverse proxy (code-server, opencode web, filebrowser, dufs, glances, etc.)
	mux.HandleFunc("/web/{name}", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		w.Header().Set("Location", name+"/")
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/web/{name}/", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		sys, err := s.Get()
		if err != nil {
			http.Error(w, "failed to load system", http.StatusInternalServerError)
			return
		}
		meta := sys.Config.AppMeta[name]
		appCmd, envOverrides := store.ResolveLaunch(name, meta)
		webMgr.Serve(w, req, name, appCmd, meta.Port, envOverrides)
	})

	// Live per-app ttyd reverse proxy (HTTP + WebSocket on DevDeck's single port)
	mux.HandleFunc("/term/{name}", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		w.Header().Set("Location", name+"/")
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/term/{name}/", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		sys, err := s.Get()
		if err != nil {
			http.Error(w, "failed to load system", http.StatusInternalServerError)
			return
		}
		meta := sys.Config.AppMeta[name]
		appCmd, envOverrides := store.ResolveLaunch(name, meta)
		termMgr.Serve(w, req, name, appCmd, sys.Config.Shell, envOverrides)
	})

	// Launch an installed Arch app in a new tab (Umbrel-style)
	mux.HandleFunc("GET /apps/{name}", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		sys, err := s.Get()
		if err != nil {
			http.Error(w, "failed to load system", http.StatusInternalServerError)
			return
		}
		meta := sys.Config.AppMeta[name]
		if meta.Mode == "" {
			if name == "ttyd" {
				meta.Mode = "web"
			} else {
				meta.Mode = "terminal"
			}
		}

		// Auto-detect GUI Electron/desktop apps (antigravity, zed, vscodium-bin, or /opt/*/chrome-sandbox)
		// even if older system.json saved mode="terminal".
		lcName := strings.ToLower(name)
		knownGUI := lcName == "antigravity" || lcName == "zed" || lcName == "vscodium-bin" ||
			fileExists("/opt/"+name+"/chrome-sandbox") ||
			(lcName == "antigravity" && fileExists("/opt/Antigravity/chrome-sandbox"))
		if meta.Mode == "gui" || (knownGUI && meta.Mode != "web") {
			appCmd, envOverrides := store.ResolveLaunch(name, meta)
			if err := guiMgr.LaunchApp(name, appCmd, envOverrides); err != nil {
				http.Error(w, "failed to start GUI app: "+err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Location", "../gui/")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}

		// Native web apps (code-server, opencode web, filebrowser, dufs, glances, jupyterlab, marimo)
		// auto-start on demand and proxy through DevDeck's single port!
		if meta.Mode == "web" && name != "ttyd" && meta.Port > 0 {
			w.Header().Set("Location", "../web/"+name+"/")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}

		// Default: launch a real interactive ttyd web terminal session proxied on DevDeck's single port!
		if termMgr.Available() {
			w.Header().Set("Location", "../term/"+name+"/")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}

		// Fallback if ttyd binary isn't installed in this environment
		if meta.Cmd == "" {
			meta.Cmd = name
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><body style="background:#0b0b0d;color:#f4f4f5;font-family:monospace;padding:32px"><h2>%s</h2><p>ttyd is not installed in this environment. Restart DevDeck so it picks up <code>~/.local/bin/ttyd</code>, or run:</p><pre>%s</pre></body></html>`,
			htmlEscape(name), htmlEscape(meta.Cmd))
	})

	devMode := strings.ToLower(strings.TrimSpace(os.Getenv("DEV_MODE")))
	var fileHandler http.Handler
	if devMode == "1" || devMode == "true" || devMode == "yes" {
		log.Printf("DEV_MODE enabled: serving ./web directly from disk (no-store)")
		raw := http.FileServer(http.Dir("web"))
		fileHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			raw.ServeHTTP(w, r)
		})
	} else {
		sub, err := fs.Sub(webFS, "web")
		if err != nil {
			log.Fatalf("embed web: %v", err)
		}
		fileHandler = http.FileServer(http.FS(sub))
	}
	mux.Handle("/", fileHandler)

	log.Printf("DevDeck listening on http://localhost:%s (data: %s)", port, dataDir)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func lintDockerfile(df string) []LintTip {
	tips := []LintTip{}
	upper := strings.ToUpper(df)
	if !strings.Contains(upper, "FROM ") {
		tips = append(tips, LintTip{Level: "warn", Message: "Missing FROM instruction."})
	}
	if strings.Contains(df, "pacman -S") && !strings.Contains(df, "pacman -Scc") {
		tips = append(tips, LintTip{Level: "info", Message: "Enable cache cleanup (pacman -Scc) to keep image smaller."})
	}
	if !strings.Contains(upper, "USER ") {
		tips = append(tips, LintTip{Level: "info", Message: "Container runs as root — set a UID 1000 user for /Home/Dev."})
	}
	if strings.Contains(df, "yay -S") && !strings.Contains(df, "USER ") {
		tips = append(tips, LintTip{Level: "warn", Message: "yay/makepkg must run as a non-root user."})
	}
	return tips
}

func escapeSSE(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", " ")
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func autoSyncMissingPackages(s *store.Store, r runner.Runner, logs *runner.LogHub) {
	detail, err := s.Get()
	if err != nil {
		return
	}
	missing := []string{}
	all := append(append([]string(nil), detail.Config.PacmanPackages...), detail.Config.AURPackages...)
	for _, pkg := range all {
		if pkg == "" {
			continue
		}
		if exec.Command("pacman", "-Q", pkg).Run() != nil {
			missing = append(missing, pkg)
		}
	}
	if len(missing) == 0 {
		return
	}
	log.Printf("Auto-syncing %d missing packages after container start: %s", len(missing), strings.Join(missing, ", "))
	logs.Append(fmt.Sprintf("Container updated — auto-restoring %d packages: %s", len(missing), strings.Join(missing, ", ")))
	_ = r.Rebuild()
}

func devModeOn() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("DEV_MODE")))
	return v == "1" || v == "true" || v == "yes"
}

func findInstalledArchIcon(pkg string) string {
	if _, err := exec.LookPath("pacman"); err != nil {
		return ""
	}
	out, err := exec.Command("pacman", "-Ql", pkg).Output()
	if err != nil {
		return ""
	}
	var best string
	bestScore := -1
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		p := fields[1]
		lc := strings.ToLower(p)
		if !strings.HasSuffix(lc, ".png") && !strings.HasSuffix(lc, ".webp") {
			continue
		}
		score := -1
		if strings.Contains(lc, "/icons/hicolor/256x256/") {
			score = 100
		} else if strings.Contains(lc, "/icons/hicolor/512x512/") {
			score = 95
		} else if strings.Contains(lc, "/icons/hicolor/128x128/") {
			score = 90
		} else if strings.Contains(lc, "/pixmaps/") {
			score = 70
		} else if strings.Contains(lc, "/icons/") && strings.Contains(lc, "apps") {
			score = 60
		} else if strings.Contains(lc, "/opt/") && strings.Contains(lc, "icon") {
			score = 50
		}
		if score > bestScore && fileExists(p) {
			best = p
			bestScore = score
		}
	}
	return best
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]any{"error": err.Error()})
}
