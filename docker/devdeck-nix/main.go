package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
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

var appVersion = "0.1.9"

func main() {
	port := envOr("PORT", "7691")
	dataDir := envOr("DATA_DIR", "./data")
	mockEnv := strings.ToLower(strings.TrimSpace(os.Getenv("MOCK_NIX")))

	// Ensure Nix profile & ~/.local/bin are first on PATH for every child process.
	home := envOr("HOME", "/home/coder")
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		absData = dataDir
	}
	prependPath(
		filepath.Join(absData, "profile", "bin"),
		"/nix/var/nix/profiles/default/bin",
		filepath.Join(home, ".nix-profile", "bin"),
		filepath.Join(home, ".local", "bin"),
	)

	s, err := store.New(absData)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	logs := runner.NewLogHub()
	pkgClient := packages.NewClient()
	if detail, err := s.Get(); err == nil {
		pkgClient.SetChannel(detail.Config.Channel)
	}
	termMgr := terminal.NewManager()
	defer termMgr.StopAll()
	guiMgr := gui.NewManager()
	defer guiMgr.StopAll()
	webMgr := webproc.NewManager()
	defer webMgr.StopAll()
	agySup := agydaemon.New(s, logs)
	defer agySup.StopLoop()

	nixOK := runner.DetectNix()
	useMock := !nixOK
	switch mockEnv {
	case "1", "true", "yes":
		useMock = true
	case "0", "false", "no":
		useMock = !nixOK
	}

	var r runner.Runner
	if useMock {
		r = runner.NewMockRunner(s, logs)
		log.Printf("DevDeck Nix running in PREVIEW mode (nix present: %v)", nixOK)
	} else {
		r = runner.NewSelfRunner(s, logs)
		log.Printf("DevDeck Nix running in SELF-CONTAINED Nix mode")
		go agySup.StartLoop()
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, req *http.Request) {
		sys, _ := s.Get()
		active := append(termMgr.ActiveNames(), webMgr.ActiveNames()...)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"version":          appVersion,
			"engine":           "nix",
			"mockMode":         r.IsMock(),
			"nixHost":          nixOK,
			"ttydAvailable":    termMgr.Available(),
			"guiAvailable":     guiMgr.Available(),
			"status":           sys.Status,
			"dirty":            sys.Dirty,
			"activeGeneration": sys.ActiveGeneration,
			"activeApps":       active,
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

	mux.HandleFunc("GET /api/apps/{name}/logs", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		if name == "" || strings.ContainsAny(name, "/\\..") {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid app name"))
			return
		}
		content, err := webMgr.ReadLog(name, 200)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"name": name,
			"log":  content,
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
			Config store.NixConfig `json:"config"`
			Files  *store.Files    `json:"files"`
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
		pkgClient.SetChannel(detail.Config.Channel)
		agySup.Reconcile()
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("GET /api/defaults", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, store.DefaultConfig())
	})

	mux.HandleFunc("POST /api/render", func(w http.ResponseWriter, req *http.Request) {
		var cfg store.NixConfig
		if err := json.NewDecoder(req.Body).Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, store.RenderFiles(cfg))
	})

	mux.HandleFunc("POST /api/system/rebuild", func(w http.ResponseWriter, req *http.Request) {
		if err := r.Rebuild(); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		detail, _ := s.Get()
		writeJSON(w, http.StatusAccepted, detail)
	})

	mux.HandleFunc("POST /api/system/cancel", func(w http.ResponseWriter, req *http.Request) {
		canceled := r.Cancel()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "canceled": canceled})
	})

	mux.HandleFunc("POST /api/system/update-lock", func(w http.ResponseWriter, req *http.Request) {
		if err := r.UpdateLock(); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
	})

	mux.HandleFunc("GET /api/system/generations", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"generations": r.ListGenerations(),
		})
	})

	mux.HandleFunc("POST /api/system/rollback", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Generation string `json:"generation"`
		}
		_ = json.NewDecoder(req.Body).Decode(&body)
		gen, err := r.Rollback(body.Generation)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "generation": gen})
	})

	mux.HandleFunc("POST /api/system/gc", func(w http.ResponseWriter, req *http.Request) {
		if err := r.CollectGarbage(); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true})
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

	// Export declarative files (flake.nix, flake.lock, standalone Dockerfile, compose.yaml)
	mux.HandleFunc("GET /api/export/{file}", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("file")
		detail, err := s.Get()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		var content, filename, contentType string
		switch name {
		case "flake.nix":
			content = detail.Files.FlakeNix
			filename = "flake.nix"
			contentType = "text/plain; charset=utf-8"
		case "dockerfile", "Dockerfile":
			content = store.RenderDockerfile(detail.Config)
			filename = "Dockerfile"
			contentType = "text/plain; charset=utf-8"
		case "compose.yaml":
			content = detail.Files.Compose
			filename = "compose.yaml"
			contentType = "text/yaml; charset=utf-8"
		case "flake.lock":
			b, err := os.ReadFile(filepath.Join(s.Dir(), "flake.lock"))
			if err != nil {
				writeErr(w, http.StatusNotFound, fmt.Errorf("flake.lock not generated yet — click Rebuild first"))
				return
			}
			content = string(b)
			filename = "flake.lock"
			contentType = "application/json; charset=utf-8"
		default:
			writeErr(w, http.StatusNotFound, fmt.Errorf("unknown export file: %s", name))
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(content))
	})

	mux.HandleFunc("GET /api/system/logs/snapshot", func(w http.ResponseWriter, req *http.Request) {
		sys, _ := s.Get()
		writeJSON(w, http.StatusOK, map[string]any{
			"status":           sys.Status,
			"dirty":            sys.Dirty,
			"activeGeneration": sys.ActiveGeneration,
			"lines":            logs.Snapshot(),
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

	mux.HandleFunc("POST /api/lint", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, []any{})
	})

	mux.HandleFunc("GET /api/packages/search", func(w http.ResponseWriter, req *http.Request) {
		res := pkgClient.Search(req.Context(), req.URL.Query().Get("q"), req.URL.Query().Get("source"))
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/apps/{name}/icon", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		if name == "" || strings.ContainsAny(name, "/\\..") {
			http.NotFound(w, req)
			return
		}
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
			fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>DevDeck Nix Desktop</title><script>
const base = location.pathname.replace(/\/gui\/?$/, '').replace(/^\//, '');
const wsPath = (base ? base + '/' : '') + 'gui/websockify';
location.replace('vnc.html?autoconnect=1&resize=scale&path=' + encodeURIComponent(wsPath));
</script></head><body style="background:#0b0b0d;color:#f4f4f5;font-family:monospace;padding:24px">Opening desktop…</body></html>`)
			return
		}
		guiMgr.ServeStatic(w, req)
	})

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

	mux.HandleFunc("GET /apps/{name}", func(w http.ResponseWriter, req *http.Request) {
		name := req.PathValue("name")
		sys, err := s.Get()
		if err != nil {
			http.Error(w, "failed to load system", http.StatusInternalServerError)
			return
		}
		meta := sys.Config.AppMeta[name]
		if meta.Mode == "" {
			meta.Mode = "terminal"
		}
		if meta.Mode == "gui" {
			w.Header().Set("Location", "../gui/")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		if meta.Mode == "web" {
			w.Header().Set("Location", "../web/"+name+"/")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		if termMgr.Available() {
			w.Header().Set("Location", "../term/"+name+"/")
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><body style="background:#0b0b0d;color:#f4f4f5;font-family:monospace;padding:32px"><h2>%s</h2><p>ttyd is not installed in this environment.</p><pre>%s</pre></body></html>`,
			htmlEscape(name), htmlEscape(meta.Cmd))
	})

	var fileHandler http.Handler
	if devModeOn() {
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

	log.Printf("DevDeck Nix listening on http://localhost:%s (data: %s)", port, absData)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func prependPath(dirs ...string) {
	cur := os.Getenv("PATH")
	parts := append([]string{}, dirs...)
	if cur != "" {
		parts = append(parts, cur)
	}
	_ = os.Setenv("PATH", strings.Join(parts, ":"))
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

func devModeOn() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("DEV_MODE")))
	return v == "1" || v == "true" || v == "yes"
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
