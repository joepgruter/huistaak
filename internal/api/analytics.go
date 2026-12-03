package api

import (
	"net/http"
	"strconv"

	"huistaak/internal/store"
)

type ActivityDay = store.ActivityDay
type LeaderboardEntry = store.LeaderboardEntry


func daysParam(r *http.Request, def int) int {
	if d := r.URL.Query().Get("days"); d != "" {
		if v, err := strconv.Atoi(d); err == nil && v >= 1 && v <= 3650 {
			return v
		}
	}
	return def
}

func (s *Server) analyticsSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Store.AnalyticsSummary(r.Context(), s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) analyticsLeaderboard(w http.ResponseWriter, r *http.Request) {
	days := daysParam(r, 30)
	entries, err := s.Store.AnalyticsLeaderboard(r.Context(), s.now(), days)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if entries == nil {
		entries = []LeaderboardEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "entries": entries})
}

func (s *Server) analyticsActivity(w http.ResponseWriter, r *http.Request) {
	days := daysParam(r, 90)
	daysList, err := s.Store.AnalyticsActivity(r.Context(), s.now(), days)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if daysList == nil {
		daysList = []ActivityDay{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "activity": daysList})
}

func (s *Server) analyticsOverdue(w http.ResponseWriter, r *http.Request) {
	report, err := s.Store.AnalyticsOverdue(r.Context(), s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
