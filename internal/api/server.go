package api

import (
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"

	"fractal-runner/internal/runner"
)

// Server serves the REST API, WebSocket PTY bridge, and embedded WebUI.
type Server struct {
	dispatcher *runner.Dispatcher
	webFS      fs.FS
}

func NewServer(dispatcher *runner.Dispatcher, webFS fs.FS) *Server {
	return &Server{
		dispatcher: dispatcher,
		webFS:      webFS,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/tree", s.handleTree)
	mux.HandleFunc("/api/repos", s.handleRepos)
	mux.HandleFunc("/api/repos/clone", s.handleRepoClone)
	mux.HandleFunc("/api/roots", s.handleRoots)
	mux.HandleFunc("/api/nodes/", s.handleNodes)
	mux.HandleFunc("/ws/pty/", s.handlePTYWS)
	mux.HandleFunc("/", s.handleStatic)
	return mux
}

func (s *Server) handleTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snap, err := s.dispatcher.Snapshot()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleRepos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RepoPath   string `json:"repoPath"`
		BaseBranch string `json:"baseBranch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.RepoPath) == "" {
		http.Error(w, "repository path is required", http.StatusBadRequest)
		return
	}
	absPath, err := s.dispatcher.CreateRepo(req.RepoPath, req.BaseBranch)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":       true,
		"repoPath": absPath,
	})
}

func (s *Server) handleRepoClone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		RepoURL    string `json:"repoUrl"`
		RepoPath   string `json:"repoPath"`
		BaseBranch string `json:"baseBranch"`
		TaskName   string `json:"taskName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.RepoURL) == "" {
		http.Error(w, "repository URL is required", http.StatusBadRequest)
		return
	}
	absPath, branch, err := s.dispatcher.CloneRepo(r.Context(), req.RepoURL, req.RepoPath, req.BaseBranch, req.TaskName)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ok":         true,
		"repoPath":   absPath,
		"baseBranch": branch,
	})
}

func (s *Server) handleRoots(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name       string `json:"name"`
		Goal       string `json:"goal"`
		Role       string `json:"role"`
		RepoURL    string `json:"repoUrl"`
		RepoPath   string `json:"repoPath"`
		BaseBranch string `json:"baseBranch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.dispatcher.CreateRoot(req.Name, req.Role, req.Goal, req.RepoURL, req.RepoPath, req.BaseBranch); err != nil {
		if strings.Contains(err.Error(), "already exists") {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	rawPath := r.URL.EscapedPath()
	trimmed := strings.TrimPrefix(rawPath, "/api/nodes/")

	switch {
	case strings.HasSuffix(trimmed, "/answer") && r.Method == http.MethodPost:
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/answer"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Answer string `json:"answer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.SubmitAnswer(nodeID, req.Answer); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case strings.HasSuffix(trimmed, "/repo") && (r.Method == http.MethodPost || r.Method == http.MethodPut):
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/repo"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			RepoURL    string `json:"repoUrl"`
			RepoPath   string `json:"repoPath"`
			BaseBranch string `json:"baseBranch"`
			Clone      bool   `json:"clone"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gitCfg, err := s.dispatcher.UpdateNodeRepo(r.Context(), nodeID, req.RepoURL, req.RepoPath, req.BaseBranch, req.Clone)
		if err != nil {
			if strings.Contains(err.Error(), "already exists") {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"repoUrl":    gitCfg.RepoURL,
			"repoPath":   gitCfg.RepoPath,
			"baseBranch": gitCfg.BaseBranch,
		})

	case strings.HasSuffix(trimmed, "/goal") && (r.Method == http.MethodPost || r.Method == http.MethodPut):
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/goal"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Goal string `json:"goal"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.UpdateGoal(nodeID, req.Goal); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case strings.HasSuffix(trimmed, "/chat") && r.Method == http.MethodPost:
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/chat"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.SendChat(nodeID, req.Message); err != nil {
			log.Printf("[api] chat failed node=%s err=%v", nodeID, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case strings.HasSuffix(trimmed, "/interrupt") && r.Method == http.MethodPost:
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/interrupt"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Instruction string `json:"instruction"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.SendChat(nodeID, req.Instruction); err != nil {
			log.Printf("[api] interrupt failed node=%s err=%v", nodeID, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case strings.HasSuffix(trimmed, "/pause") && r.Method == http.MethodPost:
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/pause"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Pause bool `json:"pause"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.SetPause(nodeID, req.Pause); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case strings.HasSuffix(trimmed, "/children") && r.Method == http.MethodPost:
		parentID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/children"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Name string `json:"name"`
			Role string `json:"role"`
			Goal string `json:"goal"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.AddChild(parentID, req.Name, req.Role, req.Goal); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})

	case strings.HasSuffix(trimmed, "/diff") && r.Method == http.MethodGet:
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/diff"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		diff, err := s.dispatcher.GitDiff(nodeID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"diff": diff})

	case strings.HasSuffix(trimmed, "/takeover") && r.Method == http.MethodPost:
		nodeID, err := unescapeNodeID(strings.TrimSuffix(trimmed, "/takeover"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			TakeOver bool `json:"takeOver"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.dispatcher.SetTakeOver(nodeID, req.TakeOver); err != nil {
			log.Printf("[api] takeover failed node=%s takeOver=%v err=%v", nodeID, req.TakeOver, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handlePTYWS(w http.ResponseWriter, r *http.Request) {
	nodeID, err := unescapeNodeID(strings.TrimPrefix(r.URL.EscapedPath(), "/ws/pty/"))
	if err != nil || nodeID == "" {
		http.Error(w, "invalid node id", http.StatusBadRequest)
		return
	}

	ws, err := upgradeWebSocket(w, r)
	if err != nil {
		return
	}
	defer ws.Close()

	recent, ch, unsub := s.dispatcher.SubscribeConsole(nodeID)
	defer unsub()

	if len(recent) > 0 {
		_ = ws.WriteText(recent)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			opcode, payload, err := ws.ReadFrame()
			if err != nil || opcode == 0x8 {
				return
			}
			if opcode == 0x1 || opcode == 0x2 {
				_ = s.dispatcher.WriteConsoleInput(nodeID, payload)
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		case chunk, ok := <-ch:
			if !ok {
				return
			}
			if err := ws.WriteText(chunk); err != nil {
				return
			}
		}
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.webFS == nil {
		http.NotFound(w, r)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		p = "index.html"
	}
	if _, err := fs.Stat(s.webFS, p); err != nil {
		// SPA fallback
		p = "index.html"
	}
	data, err := fs.ReadFile(s.webFS, p)
	if err != nil {
		http.Error(w, "WebUI not built yet; run `npm run build` in web/", http.StatusNotFound)
		return
	}
	switch {
	case strings.HasSuffix(p, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(p, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(p, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	}
	_, _ = w.Write(data)
}

func unescapeNodeID(raw string) (string, error) {
	return url.PathUnescape(strings.TrimSuffix(raw, "/"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
