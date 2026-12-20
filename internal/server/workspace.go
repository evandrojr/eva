package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WorkspaceConfig is stored in ~/.eva/workspaces/<id>/config.json
type WorkspaceConfig struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Path                  string `json:"path"`
	AllowOutsideWorkspace bool   `json:"allow_outside_workspace"`
	CreatedAt             string `json:"created_at"`
	UpdatedAt             string `json:"updated_at"`
}

func workspacesDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "workspaces")
}

func workspaceDir(id string) string {
	return filepath.Join(workspacesDir(), id)
}

func loadWorkspace(id string) (WorkspaceConfig, error) {
	var cfg WorkspaceConfig
	data, err := os.ReadFile(filepath.Join(workspaceDir(id), "config.json"))
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal(data, &cfg)
	return cfg, err
}

func saveWorkspace(cfg WorkspaceConfig) error {
	dir := workspaceDir(cfg.ID)
	os.MkdirAll(dir, 0755)
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(filepath.Join(dir, "config.json"), data, 0644)
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func registerWorkspaceHandlers() {
	// GET /workspaces — list all
	// POST /workspaces — create new
	http.HandleFunc("/workspaces", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		dir := workspacesDir()
		os.MkdirAll(dir, 0755)

		if r.Method == "POST" {
			var body struct {
				Name string `json:"name"`
				Path string `json:"path"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.Name == "" {
				http.Error(w, "name required", 400)
				return
			}
			if body.Path == "" {
				body.Path, _ = os.UserHomeDir()
			}
			cfg := WorkspaceConfig{
				ID:        newID(),
				Name:      body.Name,
				Path:      body.Path,
				CreatedAt: time.Now().UTC().Format(time.RFC3339),
				UpdatedAt: time.Now().UTC().Format(time.RFC3339),
			}
			if err := saveWorkspace(cfg); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			json.NewEncoder(w).Encode(cfg)
			return
		}

		// GET: list
		entries, _ := os.ReadDir(dir)
		var list []WorkspaceConfig
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			cfg, err := loadWorkspace(e.Name())
			if err == nil {
				list = append(list, cfg)
			}
		}
		if list == nil {
			list = []WorkspaceConfig{}
		}
		json.NewEncoder(w).Encode(list)
	})

	// GET /workspace?id=X — get config + memory
	// PUT /workspace?id=X — update
	// DELETE /workspace?id=X — delete
	http.HandleFunc("/workspace", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("id")
		if id == "" || strings.ContainsAny(id, "/\\.") {
			http.Error(w, "invalid id", 400)
			return
		}

		switch r.Method {
		case "GET":
			cfg, err := loadWorkspace(id)
			if err != nil {
				http.Error(w, "not found", 404)
				return
			}
			memory, _ := os.ReadFile(filepath.Join(workspaceDir(id), "memory.md"))
			json.NewEncoder(w).Encode(map[string]any{
				"workspace": cfg,
				"memory":    string(memory),
			})

		case "PUT":
			cfg, err := loadWorkspace(id)
			if err != nil {
				http.Error(w, "not found", 404)
				return
			}
			var body struct {
				Name                  string `json:"name"`
				Path                  string `json:"path"`
				Memory                string `json:"memory"`
				AllowOutsideWorkspace *bool  `json:"allow_outside_workspace"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.Name != "" {
				cfg.Name = body.Name
			}
			if body.Path != "" {
				cfg.Path = body.Path
			}
			if body.AllowOutsideWorkspace != nil {
				cfg.AllowOutsideWorkspace = *body.AllowOutsideWorkspace
			}
			cfg.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			saveWorkspace(cfg)
			// save memory (only if provided — /workspace/file handles it otherwise)
			if body.Memory != "" {
				memPath := filepath.Join(workspaceDir(id), "memory.md")
				os.MkdirAll(workspaceDir(id), 0755)
				os.WriteFile(memPath, []byte(body.Memory), 0644)
			}
			json.NewEncoder(w).Encode(cfg)

		case "DELETE":
			os.RemoveAll(workspaceDir(id))
			w.Write([]byte(`{"ok":true}`))

		default:
			http.Error(w, "method not allowed", 405)
		}
	})

	// GET /workspace/file?id=X&file=kanban.md — get file content
	// PUT /workspace/file?id=X&file=kanban.md — save file content
	http.HandleFunc("/workspace/file", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		file := r.URL.Query().Get("file")
		if id == "" || strings.ContainsAny(id, "/\\.") {
			http.Error(w, "invalid id", 400)
			return
		}
		// only allow known files
		allowed := map[string]bool{"kanban.md": true, "requirements.md": true, "memory.md": true}
		if !allowed[file] {
			http.Error(w, "invalid file", 400)
			return
		}
		path := filepath.Join(workspaceDir(id), file)

		if r.Method == "GET" {
			data, _ := os.ReadFile(path)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write(data)
			return
		}
		if r.Method == "PUT" || r.Method == "POST" {
			var body struct {
				Content string `json:"content"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			os.MkdirAll(filepath.Dir(path), 0755)
			os.WriteFile(path, []byte(body.Content), 0644)
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"ok":true}`))
			return
		}
		http.Error(w, "method not allowed", 405)
	})
}
