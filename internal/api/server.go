package api

import (
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"huistaak/internal/store"
)

type Server struct {
	Store *store.Store
	Token string // empty disables auth (home LAN usage)
	Now   func() time.Time
	// Static serves the embedded frontend (nil in API-only test setups).
	Static fs.FS
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// auth wraps an API handler with shared-token authentication and attaches the
// acting member (from X-Huistaak-Member / X-Huistaak-Source headers) to the
// request context so store mutations can be attributed in the audit log.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Token != "" {
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if got != s.Token {
				apiError(w, http.StatusUnauthorized, "invalid or missing token")
				return
			}
		}
		// A named source (e.g. home-assistant) is recorded even without a member.
		actor := &store.Actor{Source: r.Header.Get("X-Huistaak-Source")}
		if id, err := strconv.ParseInt(r.Header.Get("X-Huistaak-Member"), 10, 64); err == nil && id > 0 {
			actor.MemberID = &id
			if actor.Source == "" {
				actor.Source = "web"
			}
		}
		if actor.MemberID != nil || actor.Source != "" {
			r = r.WithContext(store.WithActor(r.Context(), actor))
		}
		next(w, r)
	}
}

// Handler builds the full HTTP handler: API routes plus SPA static serving.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/v1/members", s.auth(s.listMembers))
	mux.HandleFunc("POST /api/v1/members", s.auth(s.createMember))
	mux.HandleFunc("PATCH /api/v1/members/{id}", s.auth(s.updateMember))
	mux.HandleFunc("DELETE /api/v1/members/{id}", s.auth(s.deleteMember))

	mux.HandleFunc("GET /api/v1/tasks", s.auth(s.listTasks))
	mux.HandleFunc("POST /api/v1/tasks", s.auth(s.createTask))
	mux.HandleFunc("GET /api/v1/tasks/{id}", s.auth(s.getTask))
	mux.HandleFunc("PATCH /api/v1/tasks/{id}", s.auth(s.updateTask))
	mux.HandleFunc("DELETE /api/v1/tasks/{id}", s.auth(s.deleteTask))
	mux.HandleFunc("GET /api/v1/tasks/{id}/instances", s.auth(s.listTaskInstances))
	mux.HandleFunc("POST /api/v1/tasks/{id}/complete", s.auth(s.completeTaskNext))

	mux.HandleFunc("GET /api/v1/notepad", s.auth(s.notepad))
	mux.HandleFunc("GET /api/v1/instances/open", s.auth(s.listOpenInstances))
	mux.HandleFunc("GET /api/v1/instances/{id}", s.auth(s.getInstance))
	mux.HandleFunc("POST /api/v1/instances/{id}/complete", s.auth(s.completeInstance))
	mux.HandleFunc("POST /api/v1/instances/{id}/reopen", s.auth(s.reopenInstance))

	mux.HandleFunc("GET /api/v1/shopping", s.auth(s.listShopping))
	mux.HandleFunc("POST /api/v1/shopping", s.auth(s.createShopping))
	mux.HandleFunc("POST /api/v1/shopping/clear-checked", s.auth(s.clearCheckedShopping))
	mux.HandleFunc("PATCH /api/v1/shopping/{id}", s.auth(s.updateShopping))
	mux.HandleFunc("DELETE /api/v1/shopping/{id}", s.auth(s.deleteShopping))
	mux.HandleFunc("POST /api/v1/shopping/{id}/check", s.auth(s.checkShopping))

	mux.HandleFunc("GET /api/v1/analytics/summary", s.auth(s.analyticsSummary))
	mux.HandleFunc("GET /api/v1/analytics/leaderboard", s.auth(s.analyticsLeaderboard))
	mux.HandleFunc("GET /api/v1/analytics/activity", s.auth(s.analyticsActivity))
	mux.HandleFunc("GET /api/v1/analytics/overdue", s.auth(s.analyticsOverdue))

	mux.HandleFunc("GET /api/v1/audit", s.auth(s.listAudit))

	// SPA catch-all: serve real files; fall back to index.html for app routes.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if s.Static == nil {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			apiError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if f, err := s.Static.Open(path); err == nil {
			f.Close()
			http.ServeFileFS(w, r, s.Static, path)
			return
		}
		http.ServeFileFS(w, r, s.Static, "index.html")
	})

	return mux
}
