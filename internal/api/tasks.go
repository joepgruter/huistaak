package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"huistaak/internal/model"
	"huistaak/internal/store"
)

type taskBody struct {
	Title          *string               `json:"title"`
	Description    *string               `json:"description"`
	Type           *model.TaskType       `json:"type"`
	RecurrenceType *model.RecurrenceType `json:"recurrence_type"`
	IntervalValue  *int                  `json:"interval_value"`
	IntervalUnit   *model.IntervalUnit   `json:"interval_unit"`
	Cron           *string               `json:"cron"`
	AssignMode     *string               `json:"assign_mode"`
	AssigneeID     *int64                `json:"assignee_id"`
	CreatedBy      *int64                `json:"created_by"`
	DueAt          *time.Time            `json:"due_at"`
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.Store.ListTasks(r.Context(), s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if tasks == nil {
		tasks = []model.Task{}
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := s.Store.GetTask(r.Context(), id, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var body taskBody
	if !readJSON(w, r, &body) {
		return
	}
	if body.Title == nil {
		apiError(w, http.StatusBadRequest, "title is required")
		return
	}
	ttype := model.TaskSingle
	if body.Type != nil {
		ttype = *body.Type
	}
	in := store.TaskInput{
		Title:          *body.Title,
		Description:    body.Description,
		Type:           ttype,
		RecurrenceType: body.RecurrenceType,
		IntervalValue:  body.IntervalValue,
		IntervalUnit:   body.IntervalUnit,
		Cron:           body.Cron,
		AssignMode:     derefOrEmptyStr(body.AssignMode),
		AssigneeID:     body.AssigneeID,
		CreatedBy:      body.CreatedBy,
		DueAt:          body.DueAt,
	}
	t, err := s.Store.CreateTask(r.Context(), in, s.now())
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

// readTaskBody decodes a request body into both the typed struct and a raw
// key map, so the handler can distinguish "absent" from "explicitly null".
func readTaskBody(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, taskBody, bool) {
	defer r.Body.Close()
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apiError(w, http.StatusBadRequest, "invalid request body")
		return nil, taskBody{}, false
	}
	var body taskBody
	if err := json.Unmarshal(data, &body); err != nil {
		apiError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return nil, taskBody{}, false
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(data, &raw)
	return raw, body, true
}

// updateTask merges PATCH fields into the current definition.
func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, body, ok := readTaskBody(w, r)
	if !ok {
		return
	}
	current, err := s.Store.GetTask(r.Context(), id, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}

	in := store.TaskInput{
		Title:          current.Title,
		Description:    &current.Description,
		Type:           current.Type,
		RecurrenceType: current.RecurrenceType,
		IntervalValue:  current.IntervalValue,
		IntervalUnit:   current.IntervalUnit,
		Cron:           current.Cron,
		AssignMode:     current.AssignMode,
		AssigneeID:     current.AssigneeID,
	}
	if body.Title != nil && *body.Title != "" {
		in.Title = *body.Title
	}
	if body.Description != nil {
		in.Description = body.Description
	}
	if body.Type != nil {
		in.Type = *body.Type
	}
	if body.RecurrenceType != nil {
		in.RecurrenceType = body.RecurrenceType
	}
	if body.IntervalValue != nil {
		in.IntervalValue = body.IntervalValue
	}
	if body.IntervalUnit != nil {
		in.IntervalUnit = body.IntervalUnit
	}
	if body.Cron != nil {
		in.Cron = body.Cron
	}
	if body.AssignMode != nil {
		in.AssignMode = *body.AssignMode
	}
	if _, present := raw["assignee_id"]; present {
		// Explicitly null clears the assignee.
		in.AssigneeID = body.AssigneeID
	}
	// Switching to a single task drops all recurrence settings.
	if in.Type == model.TaskSingle {
		in.RecurrenceType, in.IntervalValue, in.IntervalUnit, in.Cron = nil, nil, nil, nil
	}

	t, err := s.Store.UpdateTask(r.Context(), id, in, s.now())
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.DueAt != nil {
		if err := s.Store.SetPendingDue(r.Context(), id, *body.DueAt); err != nil {
			handleStoreError(w, err)
			return
		}
		t, err = s.Store.GetTask(r.Context(), id, s.now())
		if err != nil {
			handleStoreError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Store.DeleteTask(r.Context(), id); err != nil {
		handleStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTaskInstances(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	instances, err := s.Store.ListInstances(r.Context(), id, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if instances == nil {
		instances = []model.TaskInstance{}
	}
	writeJSON(w, http.StatusOK, instances)
}

// completionBody is the shared body for complete endpoints: who did it plus an
// optional notepad mark (how it was struck off).
type completionBody struct {
	MemberID *int64 `json:"member_id"`
	Mark     *struct {
		Kind   string      `json:"kind"`
		Points [][]float64 `json:"points"`
	} `json:"mark"`
}

func (b *completionBody) toMark() (*store.CompletionMark, error) {
	if b.Mark == nil {
		return nil, nil
	}
	if b.Mark.Kind != "check" && b.Mark.Kind != "strike" {
		return nil, fmt.Errorf("invalid mark kind %q", b.Mark.Kind)
	}
	return &store.CompletionMark{Kind: b.Mark.Kind, Points: b.Mark.Points}, nil
}

// completeTaskNext completes the current pending instance of a task.
func (s *Server) completeTaskNext(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body completionBody
	if !readJSONOptional(w, r, &body) {
		return
	}
	mark, err := body.toMark()
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	current, err := s.Store.GetTask(r.Context(), id, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if current.NextInstance == nil {
		apiError(w, http.StatusConflict, "task has no pending instance")
		return
	}
	inst, err := s.Store.CompleteInstance(r.Context(), current.NextInstance.ID, body.MemberID, mark, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}

func (s *Server) listOpenInstances(w http.ResponseWriter, r *http.Request) {
	instances, err := s.Store.ListOpenInstances(r.Context(), s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	if instances == nil {
		instances = []model.TaskInstance{}
	}
	writeJSON(w, http.StatusOK, instances)
}

func (s *Server) getInstance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	inst, err := s.Store.GetInstance(r.Context(), id, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}

func (s *Server) completeInstance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body completionBody
	if !readJSONOptional(w, r, &body) {
		return
	}
	mark, err := body.toMark()
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	inst, err := s.Store.CompleteInstance(r.Context(), id, body.MemberID, mark, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}

func (s *Server) reopenInstance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	inst, err := s.Store.ReopenInstance(r.Context(), id, s.now())
	if err != nil {
		handleStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inst)
}
