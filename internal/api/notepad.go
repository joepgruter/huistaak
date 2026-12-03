package api

import (
	"net/http"
)

// notepad returns the data for the notepad page: open occurrences plus
// everything completed today (including their drawn marks).
func (s *Server) notepad(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.NotepadView(r.Context(), s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
