package api

import (
	"net/http"

	"huistaak/internal/model"
	"huistaak/internal/store"
)

func (s *Server) listShopping(w http.ResponseWriter, r *http.Request) {
	include := r.URL.Query().Get("include_checked") == "true"
	items, err := s.Store.ListShoppingItems(r.Context(), include)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if items == nil {
		items = []model.ShoppingItem{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) createShopping(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string  `json:"name"`
		Quantity  *string `json:"quantity"`
		Category  *string `json:"category"`
		Store     *string `json:"store"`
		CreatedBy *int64  `json:"created_by"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	it, err := s.Store.CreateShoppingItem(r.Context(), store.ShoppingInput{
		Name:     body.Name,
		Quantity: body.Quantity,
		Category: body.Category,
		Store:    body.Store,
	}, s.now())
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.CreatedBy != nil {
		// Best-effort attribution for who added the item.
		_ = s.Store.SetShoppingCreatedBy(r.Context(), it.ID, *body.CreatedBy)
		it, _ = s.Store.GetShoppingItem(r.Context(), it.ID)
	}
	writeJSON(w, http.StatusCreated, it)
}

func (s *Server) updateShopping(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Name     *string `json:"name"`
		Quantity *string `json:"quantity"`
		Category *string `json:"category"`
		Store    *string `json:"store"`
		Position *int    `json:"position"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Position != nil {
		if err := s.Store.SetShoppingPosition(r.Context(), id, *body.Position); err != nil {
			handleStoreError(w, err)
			return
		}
	}
	in := store.ShoppingInput{Name: "", Quantity: body.Quantity, Category: body.Category, Store: body.Store}
	if body.Name != nil {
		in.Name = *body.Name
	}
	it, err := s.Store.UpdateShoppingItem(r.Context(), id, in)
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) deleteShopping(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Store.DeleteShoppingItem(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) checkShopping(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Checked  *bool  `json:"checked"`
		MemberID *int64 `json:"member_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	checked := true
	if body.Checked != nil {
		checked = *body.Checked
	}
	it, err := s.Store.CheckShoppingItem(r.Context(), id, checked, body.MemberID, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) clearCheckedShopping(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.ClearCheckedShopping(r.Context())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
}
