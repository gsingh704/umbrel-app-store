package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"

	"devdeck/internal/runner"
	"devdeck/internal/store"
)

//go:embed web/*
var webFS embed.FS

type LintTip struct {
	Level   string `json:"level"` // info, warn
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

	dockerOK := runner.DetectDocker()
	useMock := true
	switch mockEnv {
	case "1", "true", "yes":
		useMock = true
	case "0", "false", "no":
		useMock = !dockerOK
	default:
		useMock = !dockerOK
	}

	var r runner.Runner
	if useMock {
		r = runner.NewMockRunner(s, logs)
		log.Printf("DevDeck running in MOCK_DOCKER mode (docker socket present: %v)", dockerOK)
	} else {
		r = runner.NewRealRunner(s, logs)
		log.Printf("DevDeck running in LIVE Docker mode")
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, req *http.Request) {
		templates, _ := s.ListTemplates("", "")
		workspaces, _ := s.ListWorkspaces()
		running := 0
		for _, ws := range workspaces {
			if ws.Status == "running" {
				running++
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":              true,
			"mockMode":        r.IsMock(),
			"dockerAvailable": dockerOK,
			"templateCount":   len(templates),
			"workspaceCount":  len(workspaces),
			"runningCount":    running,
		})
	})

	mux.HandleFunc("GET /api/templates", func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query().Get("q")
		cat := req.URL.Query().Get("category")
		items, err := s.ListTemplates(q, cat)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, items)
	})

	mux.HandleFunc("GET /api/templates/{id}", func(w http.ResponseWriter, req *http.Request) {
		item, err := s.GetTemplate(req.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	})

	mux.HandleFunc("GET /api/workspaces", func(w http.ResponseWriter, req *http.Request) {
		items, err := s.ListWorkspaces()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, items)
	})

	mux.HandleFunc("POST /api/workspaces", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Name       string `json:"name"`
			TemplateID string `json:"templateId"`
			Port       int    `json:"port"`
			SharedHome bool   `json:"sharedHome"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if body.TemplateID == "" {
			body.TemplateID = "arch-dev"
		}
		detail, err := s.CreateWorkspace(body.Name, body.TemplateID, body.Port, body.SharedHome)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, detail)
	})

	mux.HandleFunc("GET /api/workspaces/{id}", func(w http.ResponseWriter, req *http.Request) {
		item, err := s.GetWorkspace(req.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	})

	mux.HandleFunc("PUT /api/workspaces/{id}", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Name       *string      `json:"name"`
			Port       *int         `json:"port"`
			SharedHome *bool        `json:"sharedHome"`
			Files      *store.Files `json:"files"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		item, err := s.UpdateWorkspace(req.PathValue("id"), body.Name, body.Port, body.SharedHome, body.Files)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	})

	mux.HandleFunc("DELETE /api/workspaces/{id}", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		_ = r.Remove(id)
		if err := s.DeleteWorkspace(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	mux.HandleFunc("POST /api/workspaces/{id}/start", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		if err := r.Start(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		item, _ := s.GetWorkspace(id)
		writeJSON(w, http.StatusOK, item.Workspace)
	})

	mux.HandleFunc("POST /api/workspaces/{id}/stop", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		if err := r.Stop(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		item, _ := s.GetWorkspace(id)
		writeJSON(w, http.StatusOK, item.Workspace)
	})

	mux.HandleFunc("POST /api/workspaces/{id}/rebuild", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		if err := r.Rebuild(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		item, _ := s.GetWorkspace(id)
		writeJSON(w, http.StatusAccepted, item.Workspace)
	})

	mux.HandleFunc("GET /api/workspaces/{id}/logs", func(w http.ResponseWriter, req *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		id := req.PathValue("id")
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		hist, ch, unsub := logs.Subscribe(id)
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
		var body struct {
			Dockerfile string `json:"dockerfile"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, lintDockerfile(body.Dockerfile))
	})

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))

	addr := ":" + port
	log.Printf("DevDeck listening on http://localhost:%s (data: %s)", port, dataDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func lintDockerfile(df string) []LintTip {
	tips := []LintTip{}
	upper := strings.ToUpper(df)
	if !strings.Contains(upper, "FROM ") {
		tips = append(tips, LintTip{Level: "warn", Message: "Missing FROM instruction — pick a base image."})
	}
	if strings.Contains(df, "pacman -S") && !strings.Contains(df, "pacman -Scc") && !strings.Contains(df, "--noconfirm") {
		tips = append(tips, LintTip{Level: "warn", Message: "Add --noconfirm and clean cache (pacman -Scc) to keep Arch images small."})
	}
	if strings.Contains(df, "pacman -S") && !strings.Contains(df, "pacman -Scc") {
		tips = append(tips, LintTip{Level: "info", Message: "Tip: run `pacman -Scc --noconfirm` after installing to shrink image size."})
	}
	if strings.Contains(df, "apt-get install") && !strings.Contains(df, "/var/lib/apt/lists") {
		tips = append(tips, LintTip{Level: "info", Message: "Tip: add `rm -rf /var/lib/apt/lists/*` to shrink Debian/Ubuntu layers."})
	}
	if !strings.Contains(upper, "USER ") {
		tips = append(tips, LintTip{Level: "info", Message: "Runs as root — consider adding a non-root UID 1000 `coder` user for Umbrel /Home/Dev."})
	}
	if !strings.Contains(upper, "EXPOSE ") {
		tips = append(tips, LintTip{Level: "info", Message: "No EXPOSE port declared (optional, recommended for web terminals)."})
	}
	return tips
}

func escapeSSE(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", " ")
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
