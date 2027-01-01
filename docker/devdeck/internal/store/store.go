package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var slugRe = regexp.MustCompile(`[^a-z0-9-]+`)

type Template struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Tagline      string   `json:"tagline"`
	Description  string   `json:"description"`
	Distro       string   `json:"distro"`
	Category     string   `json:"category"`
	BaseImage    string   `json:"baseImage"`
	DefaultPort  int      `json:"defaultPort"`
	DefaultShell string   `json:"defaultShell"`
	Packages     []string `json:"packages"`
	AURPackages  []string `json:"aurPackages,omitempty"`
	Featured     bool     `json:"featured,omitempty"`
	Maintainer   string   `json:"maintainer,omitempty"`
}

type Workspace struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	TemplateID  string `json:"templateId"`
	Distro      string `json:"distro"`
	Status      string `json:"status"` // stopped, building, running, error
	Port        int    `json:"port"`
	SharedHome  bool   `json:"sharedHome"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	LastBuildAt string `json:"lastBuildAt,omitempty"`
	LastError   string `json:"lastError,omitempty"`
}

type Files struct {
	Dockerfile string `json:"dockerfile"`
	Compose    string `json:"compose"`
	Env        string `json:"env"`
}

type TemplateDetail struct {
	Template
	Files Files `json:"files"`
}

type WorkspaceDetail struct {
	Workspace
	Files Files `json:"files"`
}

type Store struct {
	mu           sync.RWMutex
	templatesDir string
	workspacesDir string
}

func New(dataDir string) (*Store, error) {
	tDir := filepath.Join(dataDir, "templates")
	wDir := filepath.Join(dataDir, "workspaces")
	if err := os.MkdirAll(tDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(wDir, 0o755); err != nil {
		return nil, err
	}
	return &Store{templatesDir: tDir, workspacesDir: wDir}, nil
}

func (s *Store) WorkspacesDir() string {
	return s.workspacesDir
}

func (s *Store) WorkspaceDir(id string) string {
	return filepath.Join(s.workspacesDir, filepath.Base(id))
}

func Slugify(name string) string {
	v := strings.ToLower(strings.TrimSpace(name))
	v = strings.ReplaceAll(v, "_", "-")
	v = strings.ReplaceAll(v, " ", "-")
	v = slugRe.ReplaceAllString(v, "")
	v = strings.Trim(v, "-")
	if v == "" {
		v = "workspace"
	}
	return v
}

func (s *Store) ListTemplates(query, category string) ([]Template, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.templatesDir)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	cat := strings.ToLower(strings.TrimSpace(category))

	out := make([]Template, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t, err := readTemplateMeta(filepath.Join(s.templatesDir, e.Name()))
		if err != nil {
			continue
		}
		if cat != "" && cat != "all" && strings.ToLower(t.Category) != cat && strings.ToLower(t.Distro) != cat {
			continue
		}
		if q != "" {
			hay := strings.ToLower(strings.Join([]string{
				t.ID, t.Name, t.Tagline, t.Description, t.Distro, t.Category,
				strings.Join(t.Packages, " "), strings.Join(t.AURPackages, " "),
			}, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Featured != out[j].Featured {
			return out[i].Featured
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (s *Store) GetTemplate(id string) (TemplateDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	dir := filepath.Join(s.templatesDir, filepath.Base(id))
	t, err := readTemplateMeta(dir)
	if err != nil {
		return TemplateDetail{}, err
	}
	return TemplateDetail{Template: t, Files: readFiles(dir)}, nil
}

func (s *Store) ListWorkspaces() ([]Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.workspacesDir)
	if err != nil {
		return nil, err
	}
	out := make([]Workspace, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		w, err := readWorkspaceMeta(filepath.Join(s.workspacesDir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out, nil
}

func (s *Store) GetWorkspace(id string) (WorkspaceDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	dir := s.WorkspaceDir(id)
	w, err := readWorkspaceMeta(dir)
	if err != nil {
		return WorkspaceDetail{}, err
	}
	return WorkspaceDetail{Workspace: w, Files: readFiles(dir)}, nil
}

func (s *Store) CreateWorkspace(name, templateID string, port int, sharedHome bool) (WorkspaceDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tDir := filepath.Join(s.templatesDir, filepath.Base(templateID))
	t, err := readTemplateMeta(tDir)
	if err != nil {
		return WorkspaceDetail{}, fmt.Errorf("template %q not found: %w", templateID, err)
	}
	files := readFiles(tDir)

	baseID := Slugify(name)
	id := baseID
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(s.workspacesDir, id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", baseID, i)
	}

	if port <= 0 {
		port = s.nextFreePortLocked(t.DefaultPort)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	w := Workspace{
		ID:         id,
		Name:       strings.TrimSpace(name),
		TemplateID: t.ID,
		Distro:     t.Distro,
		Status:     "stopped",
		Port:       port,
		SharedHome: sharedHome,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if w.Name == "" {
		w.Name = id
	}

	// Render template placeholders in compose.yaml and .env
	files.Compose = renderCompose(files.Compose, w)
	if strings.TrimSpace(files.Env) == "" {
		files.Env = fmt.Sprintf("WORKSPACE_ID=%s\nWORKSPACE_PORT=%d\nSHARED_HOME=%t\n", w.ID, w.Port, w.SharedHome)
	} else {
		files.Env = strings.ReplaceAll(files.Env, "{{WORKSPACE_ID}}", w.ID)
		files.Env = strings.ReplaceAll(files.Env, "{{PORT}}", fmt.Sprintf("%d", w.Port))
	}

	wDir := filepath.Join(s.workspacesDir, id)
	if err := os.MkdirAll(wDir, 0o755); err != nil {
		return WorkspaceDetail{}, err
	}
	if err := writeWorkspaceMeta(wDir, w); err != nil {
		return WorkspaceDetail{}, err
	}
	if err := writeFiles(wDir, files); err != nil {
		return WorkspaceDetail{}, err
	}
	return WorkspaceDetail{Workspace: w, Files: files}, nil
}

func (s *Store) UpdateWorkspace(id string, name *string, port *int, sharedHome *bool, files *Files) (WorkspaceDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dir := s.WorkspaceDir(id)
	w, err := readWorkspaceMeta(dir)
	if err != nil {
		return WorkspaceDetail{}, err
	}
	if name != nil && strings.TrimSpace(*name) != "" {
		w.Name = strings.TrimSpace(*name)
	}
	if port != nil && *port > 0 {
		w.Port = *port
	}
	if sharedHome != nil {
		w.SharedHome = *sharedHome
	}
	w.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if err := writeWorkspaceMeta(dir, w); err != nil {
		return WorkspaceDetail{}, err
	}
	if files != nil {
		if err := writeFiles(dir, *files); err != nil {
			return WorkspaceDetail{}, err
		}
	}
	return WorkspaceDetail{Workspace: w, Files: readFiles(dir)}, nil
}

func (s *Store) SetStatus(id, status, lastError string, built bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dir := s.WorkspaceDir(id)
	w, err := readWorkspaceMeta(dir)
	if err != nil {
		return err
	}
	w.Status = status
	w.LastError = lastError
	w.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if built {
		w.LastBuildAt = w.UpdatedAt
	}
	return writeWorkspaceMeta(dir, w)
}

func (s *Store) DeleteWorkspace(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.RemoveAll(s.WorkspaceDir(id))
}

func (s *Store) nextFreePortLocked(preferred int) int {
	if preferred <= 0 {
		preferred = 7700
	}
	used := map[int]bool{}
	entries, err := os.ReadDir(s.workspacesDir)
	if err == nil {
		for _, e := range entries {
			if w, err := readWorkspaceMeta(filepath.Join(s.workspacesDir, e.Name())); err == nil {
				used[w.Port] = true
			}
		}
	}
	p := preferred
	for used[p] {
		p++
	}
	return p
}

func renderCompose(raw string, w Workspace) string {
	mountLine := "      - ./home:/home/coder"
	if w.SharedHome {
		mountLine = "      - ${SHARED_DEV_HOME:-/home/coder}:/home/coder"
	}
	out := strings.ReplaceAll(raw, "{{WORKSPACE_ID}}", w.ID)
	out = strings.ReplaceAll(out, "{{PORT}}", fmt.Sprintf("%d", w.Port))
	out = strings.ReplaceAll(out, "{{HOME_MOUNT}}", mountLine)
	return out
}

func readTemplateMeta(dir string) (Template, error) {
	b, err := os.ReadFile(filepath.Join(dir, "template.json"))
	if err != nil {
		return Template{}, err
	}
	var t Template
	if err := json.Unmarshal(b, &t); err != nil {
		return Template{}, err
	}
	if t.ID == "" {
		t.ID = filepath.Base(dir)
	}
	return t, nil
}

func readWorkspaceMeta(dir string) (Workspace, error) {
	b, err := os.ReadFile(filepath.Join(dir, "workspace.json"))
	if err != nil {
		return Workspace{}, err
	}
	var w Workspace
	if err := json.Unmarshal(b, &w); err != nil {
		return Workspace{}, err
	}
	return w, nil
}

func writeWorkspaceMeta(dir string, w Workspace) error {
	b, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "workspace.json"), append(b, '\n'), 0o644)
}

func readFiles(dir string) Files {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return ""
		}
		return string(b)
	}
	return Files{
		Dockerfile: read("Dockerfile"),
		Compose:    read("compose.yaml"),
		Env:        read(".env"),
	}
}

func writeFiles(dir string, f Files) error {
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(f.Dockerfile), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(f.Compose), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(f.Env), 0o644); err != nil {
		return err
	}
	return nil
}
