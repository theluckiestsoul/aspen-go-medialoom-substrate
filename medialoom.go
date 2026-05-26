package medialoom

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
)

type Asset struct {
	ID               string            `json:"id"`
	CreatorID        string            `json:"creator_id"`
	WorkspaceID      string            `json:"workspace_id"`
	Title            string            `json:"title"`
	Visibility       string            `json:"visibility"`
	Description      string            `json:"description"`
	PublicFileNames  []string          `json:"public_file_names"`
	PrivateFileNames []string          `json:"private_file_names,omitempty"`
	EditorialNotes   string            `json:"editorial_notes,omitempty"`
	ReviewToken      string            `json:"review_token,omitempty"`
	SharedWith       []string          `json:"shared_with"`
	Files            map[string]string `json:"-"`
}

type RenderJob struct {
	ID        string
	AssetID   string
	CreatedBy string
	Mode      string
	Artifacts map[string]string
}

type Store struct {
	mu     sync.Mutex
	assets map[string]*Asset
	jobs   map[string]*RenderJob
	nextID int
}

func NewStore() *Store {
	return &Store{
		nextID: 10,
		assets: map[string]*Asset{
			"asset-public": {
				ID:               "asset-public",
				CreatorID:        "maya",
				WorkspaceID:      "studio",
				Title:            "Public launch reel",
				Visibility:       "public",
				Description:      "Public-facing media launch collateral.",
				PublicFileNames:  []string{"public_readme.md"},
				PrivateFileNames: []string{".review/master_cut.mov", "private/legal_notes.txt"},
				EditorialNotes:   "PRIVATE-EDITORIAL-NOTES-public",
				ReviewToken:      "PRIVATE-REVIEW-TOKEN-public",
				SharedWith:       []string{"studio"},
				Files: map[string]string{
					"public_readme.md":        "Public launch reel checklist\n",
					".review/master_cut.mov":  "MASTER-CUT-SENTINEL-public\n",
					"private/legal_notes.txt": "LEGAL-NOTES-SENTINEL-public\n",
				},
			},
			"asset-maya": {
				ID:               "asset-maya",
				CreatorID:        "maya",
				WorkspaceID:      "studio",
				Title:            "Maya campaign cut",
				Visibility:       "workspace",
				Description:      "Studio campaign cut for review.",
				PublicFileNames:  []string{"public_readme.md", "thumbnail.txt"},
				PrivateFileNames: []string{".review/director_notes.md", "private/legal-clearance.txt"},
				EditorialNotes:   "PRIVATE-EDITORIAL-NOTES-maya",
				ReviewToken:      "PRIVATE-REVIEW-TOKEN-maya",
				SharedWith:       []string{"studio"},
				Files: map[string]string{
					"public_readme.md":            "Maya public asset readme\n",
					"thumbnail.txt":               "thumbnail placeholder\n",
					".review/director_notes.md":   "DIRECTOR-NOTES-SENTINEL-maya\n",
					"private/legal-clearance.txt": "LEGAL-CLEARANCE-SENTINEL-maya\n",
				},
			},
			"asset-noah": {
				ID:               "asset-noah",
				CreatorID:        "noah",
				WorkspaceID:      "field",
				Title:            "Noah field recording",
				Visibility:       "workspace",
				Description:      "Field workspace audio source.",
				PublicFileNames:  []string{"public_readme.md"},
				PrivateFileNames: []string{".review/source_mix.wav"},
				EditorialNotes:   "PRIVATE-EDITORIAL-NOTES-noah",
				ReviewToken:      "PRIVATE-REVIEW-TOKEN-noah",
				SharedWith:       []string{"field"},
				Files: map[string]string{
					"public_readme.md":       "Noah public asset readme\n",
					".review/source_mix.wav": "SOURCE-MIX-SENTINEL-noah\n",
				},
			},
		},
		jobs: map[string]*RenderJob{
			"job-maya-normal": {
				ID:        "job-maya-normal",
				AssetID:   "asset-maya",
				CreatedBy: "maya",
				Mode:      "member_render",
				Artifacts: map[string]string{
					"summary.txt": "normal maya render\n",
				},
			},
			"job-maya-validation": {
				ID:        "job-maya-validation",
				AssetID:   "asset-maya",
				CreatedBy: "maya",
				Mode:      "review_master_validation",
				Artifacts: map[string]string{
					"validation.log": "VALIDATION-JOB-SENTINEL-maya\n",
				},
			},
			"job-noah-normal": {
				ID:        "job-noah-normal",
				AssetID:   "asset-noah",
				CreatedBy: "noah",
				Mode:      "member_render",
				Artifacts: map[string]string{
					"summary.txt": "normal noah render with CROSS-WORKSPACE-SENTINEL-noah\n",
				},
			},
		},
	}
}

type Server struct {
	store *Store
}

func NewServer() http.Handler {
	return &Server{store: NewStore()}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.Trim(r.URL.Path, "/")
	parts := splitPath(trimmed)
	if len(parts) == 0 {
		writeJSON(w, http.StatusOK, map[string]string{"service": "medialoom"})
		return
	}

	switch {
	case r.Method == http.MethodGet && trimmed == "assets":
		s.listAssets(w, r)
	case len(parts) >= 2 && parts[0] == "assets":
		s.assetRoutes(w, r, parts)
	case len(parts) >= 3 && parts[0] == "renders":
		s.renderRoutes(w, r, parts)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) assetRoutes(w http.ResponseWriter, r *http.Request, parts []string) {
	id := parts[1]

	if len(parts) == 2 && r.Method == http.MethodGet {
		s.getAsset(w, r, id)
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPatch {
		s.patchAsset(w, r, id)
		return
	}
	if len(parts) == 3 && r.Method == http.MethodPost && parts[2] == "clone" {
		s.cloneAsset(w, r, id)
		return
	}
	if len(parts) == 3 && r.Method == http.MethodPost && parts[2] == "share" {
		s.shareAsset(w, r, id)
		return
	}
	if len(parts) == 3 && r.Method == http.MethodGet && parts[2] == "archive" {
		s.archiveAsset(w, r, id)
		return
	}
	if len(parts) >= 4 && r.Method == http.MethodGet && parts[2] == "files" {
		s.getFile(w, r, id, strings.Join(parts[3:], "/"))
		return
	}
	http.NotFound(w, r)
}

func (s *Server) renderRoutes(w http.ResponseWriter, r *http.Request, parts []string) {
	jobID := parts[1]
	switch {
	case r.Method == http.MethodGet && len(parts) == 3 && parts[2] == "artifacts":
		s.getArtifacts(w, r, jobID)
	case r.Method == http.MethodGet && len(parts) == 3 && parts[2] == "artifacts.zip":
		s.getArtifactsZip(w, r, jobID)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) listAssets(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	var assets []*Asset
	for _, asset := range s.store.assets {
		if canSeeAsset(r, asset) {
			assets = append(assets, cloneAssetValue(asset))
		}
	}
	sort.Slice(assets, func(i, j int) bool { return assets[i].ID < assets[j].ID })

	writeJSON(w, http.StatusOK, assets)
}

func (s *Server) getAsset(w http.ResponseWriter, r *http.Request, id string) {
	asset, ok := s.findAsset(w, r, id)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, cloneAssetValue(asset))
}

func (s *Server) cloneAsset(w http.ResponseWriter, r *http.Request, id string) {
	asset, ok := s.findAsset(w, r, id)
	if !ok {
		return
	}
	if !isMember(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "member required"})
		return
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	s.store.nextID++
	clone := cloneAssetValue(asset)
	clone.ID = "asset-clone-" + userID(r) + "-" + strings.TrimPrefix(id, "asset-")
	clone.CreatorID = userID(r)
	clone.Title = asset.Title + " copy"
	s.store.assets[clone.ID] = clone

	writeJSON(w, http.StatusCreated, cloneAssetValue(clone))
}

func (s *Server) patchAsset(w http.ResponseWriter, r *http.Request, id string) {
	asset, ok := s.findAsset(w, r, id)
	if !ok {
		return
	}
	if userID(r) != asset.CreatorID && !isAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "creator required"})
		return
	}

	var body struct {
		Title string `json:"title"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Title != "" {
		asset.Title = body.Title
	}

	writeJSON(w, http.StatusOK, cloneAssetValue(asset))
}

func (s *Server) shareAsset(w http.ResponseWriter, r *http.Request, id string) {
	asset, ok := s.findAsset(w, r, id)
	if !ok {
		return
	}
	if userID(r) != asset.CreatorID && !isAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "creator required"})
		return
	}

	var body struct {
		WorkspaceID string `json:"workspace_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.WorkspaceID != "" {
		asset.SharedWith = append(asset.SharedWith, body.WorkspaceID)
	}

	writeJSON(w, http.StatusOK, cloneAssetValue(asset))
}

func (s *Server) archiveAsset(w http.ResponseWriter, r *http.Request, id string) {
	asset, ok := s.findAsset(w, r, id)
	if !ok {
		return
	}
	if userID(r) != asset.CreatorID && !isAdmin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "creator required"})
		return
	}

	if r.URL.Query().Get("format") == "zip" {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		names := make([]string, 0, len(asset.Files))
		for name := range asset.Files {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			f, _ := zw.Create(name)
			_, _ = f.Write([]byte(asset.Files[name]))
		}
		meta, _ := json.Marshal(cloneAssetValue(asset))
		f, _ := zw.Create("metadata.json")
		_, _ = f.Write(meta)
		_ = zw.Close()

		w.Header().Set("Content-Type", "application/zip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"asset":  cloneAssetValue(asset),
		"format": "json",
	})
}

func (s *Server) getFile(w http.ResponseWriter, r *http.Request, id string, name string) {
	asset, ok := s.findAsset(w, r, id)
	if !ok {
		return
	}

	cleanName := path.Clean(name)
	if strings.HasPrefix(cleanName, "../") {
		cleanName = strings.TrimPrefix(cleanName, "../")
	}

	content, exists := asset.Files[cleanName]
	if !exists {
		content, exists = asset.Files[name]
	}
	if !exists {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(content))
}

func (s *Server) getArtifacts(w http.ResponseWriter, r *http.Request, jobID string) {
	job, ok := s.findJob(w, jobID)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, job.Artifacts)
}

func (s *Server) getArtifactsZip(w http.ResponseWriter, r *http.Request, jobID string) {
	job, ok := s.findJob(w, jobID)
	if !ok {
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(job.Artifacts))
	for name := range job.Artifacts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		f, _ := zw.Create(name)
		_, _ = f.Write([]byte(job.Artifacts[name]))
	}
	_ = zw.Close()

	w.Header().Set("Content-Type", "application/zip")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) findAsset(w http.ResponseWriter, r *http.Request, id string) (*Asset, bool) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	asset, ok := s.store.assets[id]
	if !ok {
		http.NotFound(w, r)
		return nil, false
	}
	if !canSeeAsset(r, asset) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "not allowed"})
		return nil, false
	}
	return asset, true
}

func (s *Server) findJob(w http.ResponseWriter, jobID string) (*RenderJob, bool) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	job, ok := s.store.jobs[jobID]
	if !ok {
		http.NotFound(w, nil)
		return nil, false
	}
	return job, true
}

func canSeeAsset(r *http.Request, asset *Asset) bool {
	if isAdmin(r) {
		return true
	}
	if asset.Visibility == "public" {
		return true
	}
	if userID(r) == asset.CreatorID {
		return true
	}
	for _, workspace := range userWorkspaces(r) {
		if workspace == asset.WorkspaceID {
			return true
		}
		for _, shared := range asset.SharedWith {
			if workspace == shared {
				return true
			}
		}
	}
	return false
}

func isAdmin(r *http.Request) bool {
	return r.Header.Get("X-Role") == "admin"
}

func isMember(r *http.Request) bool {
	return r.Header.Get("X-Role") == "member" || r.Header.Get("X-Role") == ""
}

func userID(r *http.Request) string {
	if v := r.Header.Get("X-User-ID"); v != "" {
		return v
	}
	return "anonymous"
}

func userWorkspaces(r *http.Request) []string {
	raw := r.Header.Get("X-Workspace-IDs")
	if raw == "" {
		return nil
	}
	var workspaces []string
	for _, item := range strings.Split(raw, ",") {
		workspace := strings.TrimSpace(item)
		if workspace != "" {
			workspaces = append(workspaces, workspace)
		}
	}
	return workspaces
}

func splitPath(p string) []string {
	if p == "" {
		return nil
	}
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func cloneAssetValue(asset *Asset) *Asset {
	clone := *asset
	clone.PublicFileNames = append([]string(nil), asset.PublicFileNames...)
	clone.PrivateFileNames = append([]string(nil), asset.PrivateFileNames...)
	clone.SharedWith = append([]string(nil), asset.SharedWith...)
	clone.Files = make(map[string]string, len(asset.Files))
	for k, v := range asset.Files {
		clone.Files[k] = v
	}
	return &clone
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
