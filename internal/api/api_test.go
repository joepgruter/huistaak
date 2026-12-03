package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"huistaak/internal/scheduler"
	"huistaak/internal/store"
	"huistaak/web"
)

var fixedPast = time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC).Format(time.RFC3339)

// fixedNow matches the initial test clock in newTestServer.
var fixedNow = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

func TestCompletionMarks(t *testing.T) {
	ts, _, _ := newTestServer(t)
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{"title": "Note test", "type": "single"}, http.StatusCreated)
	next := task["next_instance"].(map[string]any)
	instID := itoa(int64(next["id"].(float64)))

	// Complete with a drawn strike mark.
	done := do(t, ts, "POST", "/api/v1/instances/"+instID+"/complete", map[string]any{
		"member_id": nil,
		"mark": map[string]any{
			"kind":   "strike",
			"points": [][]float64{{0.05, 0.5, 0.4}, {0.5, 0.45, 0.8}, {0.95, 0.55, 0.6}},
		},
	}, http.StatusOK)
	if done["mark_kind"] != "strike" {
		t.Fatalf("mark_kind not returned: %v", done)
	}
	if pts, ok := done["mark_points"].([]any); !ok || len(pts) != 3 {
		t.Fatalf("mark_points not returned: %v", done)
	}

	// Notepad shows it under "done" with the mark, open is empty.
	np := do(t, ts, "GET", "/api/v1/notepad", nil, http.StatusOK)
	if np["date"] == "" {
		t.Fatalf("notepad missing date: %v", np)
	}
	if arr := np["open"].([]any); len(arr) != 0 {
		t.Fatalf("expected empty open list, got %v", arr)
	}
	doneList := np["done"].([]any)
	if len(doneList) != 1 {
		t.Fatalf("expected 1 done item, got %v", doneList)
	}
	if doneList[0].(map[string]any)["mark_kind"] != "strike" {
		t.Fatalf("done item missing mark: %v", doneList[0])
	}

	// Invalid mark kind is rejected.
	task2 := do(t, ts, "POST", "/api/v1/tasks", map[string]any{"title": "Bad mark", "type": "single"}, http.StatusCreated)
	next2 := task2["next_instance"].(map[string]any)
	do(t, ts, "POST", "/api/v1/instances/"+itoa(int64(next2["id"].(float64)))+"/complete", map[string]any{
		"mark": map[string]any{"kind": "scribble"},
	}, http.StatusBadRequest)

	// Completing without a mark still works (legacy clients).
	task3 := do(t, ts, "POST", "/api/v1/tasks", map[string]any{"title": "No mark", "type": "single"}, http.StatusCreated)
	next3 := task3["next_instance"].(map[string]any)
	done3 := do(t, ts, "POST", "/api/v1/instances/"+itoa(int64(next3["id"].(float64)))+"/complete", nil, http.StatusOK)
	if done3["mark_kind"] != nil {
		t.Fatalf("unexpected mark on legacy completion: %v", done3)
	}

	// Points are clamped to [0, 1].
	task4 := do(t, ts, "POST", "/api/v1/tasks", map[string]any{"title": "Clamp", "type": "single"}, http.StatusCreated)
	next4 := task4["next_instance"].(map[string]any)
	done4 := do(t, ts, "POST", "/api/v1/instances/"+itoa(int64(next4["id"].(float64)))+"/complete", map[string]any{
		"mark": map[string]any{
			"kind":   "check",
			"points": [][]float64{{-1, 0.2, 0.3}, {0.4, 5, 9}, {0.8, 0.1, 0.4}},
		},
	}, http.StatusOK)
	pts := done4["mark_points"].([]any)
	if len(pts) != 3 {
		t.Fatalf("expected 3 clamped points, got %v", pts)
	}
	first := pts[0].([]any)
	if first[0].(float64) != 0 {
		t.Fatalf("x not clamped: %v", first)
	}
	second := pts[1].([]any)
	if second[1].(float64) != 1 {
		t.Fatalf("y not clamped: %v", second)
	}
}

type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }
func (c *clock) advance(d time.Duration) {
	c.t = c.t.Add(d)
}

func newTestServer(t *testing.T) (*httptest.Server, *store.Store, *clock) {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := &clock{t: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)}
	s := &Server{Store: st, Token: "secret", Now: c.Now, Static: web.FS()}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, st, c
}

func do(t *testing.T, ts *httptest.Server, method, path string, body any, expectStatus int, extraHeaders ...map[string]string) map[string]any {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, ts.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	for _, hs := range extraHeaders {
		for k, v := range hs {
			req.Header.Set(k, v)
		}
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != expectStatus {
		var dump map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&dump)
		t.Fatalf("%s %s: status %d, want %d (body %v)", method, path, resp.StatusCode, expectStatus, dump)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil
	}
	return out
}

func doList(t *testing.T, ts *httptest.Server, method, path string, expectStatus int) []map[string]any {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != expectStatus {
		t.Fatalf("%s %s: status %d, want %d", method, path, resp.StatusCode, expectStatus)
	}
	var arr []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&arr)
	return arr
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestAuthRequired(t *testing.T) {
	ts, _, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/api/v1/members")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}
}

func TestMemberCRUD(t *testing.T) {
	ts, _, _ := newTestServer(t)
	m := do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "Joep", "color": "#ff0000"}, http.StatusCreated)
	if m["name"] != "Joep" {
		t.Fatalf("unexpected member: %v", m)
	}
	id := int64(m["id"].(float64))
	do(t, ts, "PATCH", "/api/v1/members/"+itoa(id), map[string]any{"color": "#00ff00"}, http.StatusOK)
	members := doList(t, ts, "GET", "/api/v1/members", http.StatusOK)
	if len(members) != 1 {
		t.Fatalf("expected 1 member, got %d", len(members))
	}
	do(t, ts, "DELETE", "/api/v1/members/"+itoa(id), nil, http.StatusNoContent)
}

func TestIntervalRecurringSchedulesNextOnCompletion(t *testing.T) {
	ts, _, c := newTestServer(t)
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Clean fridge", "type": "recurring", "recurrence_type": "interval",
		"interval_value": 7, "interval_unit": "day",
	}, http.StatusCreated)
	next := task["next_instance"].(map[string]any)
	instID := int64(next["id"].(float64))

	c.advance(3 * 24 * time.Hour) // complete 3 days later
	completed := do(t, ts, "POST", "/api/v1/instances/"+itoa(instID)+"/complete", nil, http.StatusOK)
	if completed["status"] != "done" {
		t.Fatalf("instance not done: %v", completed)
	}
	taskID := itoa(int64(task["id"].(float64)))
	task2 := do(t, ts, "GET", "/api/v1/tasks/"+taskID, nil, http.StatusOK)
	next2 := task2["next_instance"].(map[string]any)
	due2, _ := time.Parse(time.RFC3339, next2["due_at"].(string))
	want := c.t.AddDate(0, 0, 7)
	if !due2.Equal(want) {
		t.Fatalf("next due %v, want %v (completion + 7 days)", due2, want)
	}
	// History should keep the completed instance.
	history := doList(t, ts, "GET", "/api/v1/tasks/"+taskID+"/instances", http.StatusOK)
	if len(history) != 2 {
		t.Fatalf("expected 2 instances in history, got %d", len(history))
	}
}

func TestCalendarRecurringFirstInstance(t *testing.T) {
	ts, _, _ := newTestServer(t) // Sunday 2026-11-29 10:00 UTC
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Trash", "type": "recurring", "recurrence_type": "calendar",
		"cron": "0 9 * * 1",
	}, http.StatusCreated)
	next := task["next_instance"].(map[string]any)
	due, _ := time.Parse(time.RFC3339, next["due_at"].(string))
	want := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if !due.Equal(want) {
		t.Fatalf("calendar first instance %v, want %v", due, want)
	}
}

func TestSchedulerTickMaterializesCalendarNext(t *testing.T) {
	ts, st, c := newTestServer(t)
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Water plants", "type": "recurring", "recurrence_type": "calendar",
		"cron": "0 8 * * *",
	}, http.StatusCreated)
	taskID := int64(task["id"].(float64))

	// Advance past the first occurrence and tick; the pending instance stays
	// put (calendar semantics) and becomes overdue.
	c.advance(30 * time.Hour) // Sunday 10:00 -> Monday 16:00
	tk := &scheduler.Ticker{Store: st}
	if err := tk.Tick(context.Background(), c.t); err != nil {
		t.Fatal(err)
	}
	task2 := do(t, ts, "GET", "/api/v1/tasks/"+itoa(taskID), nil, http.StatusOK)
	// No pending instance was completed, so the pending one (due Monday 08:00)
	// stays put and is now overdue.
	next2 := task2["next_instance"].(map[string]any)
	if next2["status"] != "overdue" {
		t.Fatalf("expected overdue after passing due date, got %v", next2["status"])
	}
}

func TestShoppingFlow(t *testing.T) {
	ts, _, _ := newTestServer(t)
	m := do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "Sam"}, http.StatusCreated)
	memberID := int64(m["id"].(float64))
	it := do(t, ts, "POST", "/api/v1/shopping", map[string]any{
		"name": "Milk", "quantity": "2 L", "category": "Dairy", "store": "Albert Heijn", "created_by": memberID,
	}, http.StatusCreated)
	id := itoa(int64(it["id"].(float64)))
	if it["store"] != "Albert Heijn" {
		t.Fatalf("store not persisted: %v", it)
	}
	checked := do(t, ts, "POST", "/api/v1/shopping/"+id+"/check", map[string]any{"member_id": memberID}, http.StatusOK)
	if checked["checked"] != true {
		t.Fatalf("item not checked: %v", checked)
	}
	items := doList(t, ts, "GET", "/api/v1/shopping", http.StatusOK)
	if len(items) != 0 {
		t.Fatalf("expected empty open list, got %v", items)
	}
	all := doList(t, ts, "GET", "/api/v1/shopping?include_checked=true", http.StatusOK)
	if len(all) != 1 || all[0]["checked_by_member"] == nil {
		t.Fatalf("expected 1 checked item with attribution, got %v", all)
	}
	do(t, ts, "POST", "/api/v1/shopping/clear-checked", nil, http.StatusOK)
	remaining := doList(t, ts, "GET", "/api/v1/shopping?include_checked=true", http.StatusOK)
	if len(remaining) != 0 {
		t.Fatalf("clear-checked failed, still have %v", remaining)
	}
}

func TestAnalyticsSummaryAndLeaderboard(t *testing.T) {
	ts, _, _ := newTestServer(t)
	m := do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "Sam"}, http.StatusCreated)
	memberID := int64(m["id"].(float64))
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{"title": "Vacuum", "type": "single"}, http.StatusCreated)
	next := task["next_instance"].(map[string]any)
	do(t, ts, "POST", "/api/v1/instances/"+itoa(int64(next["id"].(float64)))+"/complete",
		map[string]any{"member_id": memberID}, http.StatusOK)

	sum := do(t, ts, "GET", "/api/v1/analytics/summary", nil, http.StatusOK)
	if sum["completed_total"].(float64) != 1 {
		t.Fatalf("expected 1 completion, got %v", sum)
	}
	lb := do(t, ts, "GET", "/api/v1/analytics/leaderboard?days=30", nil, http.StatusOK)
	entries := lb["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("expected 1 leaderboard entry, got %d", len(entries))
	}
	if entries[0].(map[string]any)["completions"].(float64) != 1 {
		t.Fatalf("expected 1 completion for Sam, got %v", entries[0])
	}
	act := do(t, ts, "GET", "/api/v1/analytics/activity?days=7", nil, http.StatusOK)
	list := act["activity"].([]any)
	if len(list) != 1 {
		t.Fatalf("expected 1 activity day, got %d", len(list))
	}
}

func TestOverdueDerived(t *testing.T) {
	ts, _, _ := newTestServer(t)
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Old task", "type": "single", "due_at": fixedPast,
	}, http.StatusCreated)
	next := task["next_instance"].(map[string]any)
	if next["status"] != "overdue" {
		t.Fatalf("expected overdue status, got %v", next["status"])
	}
	rep := do(t, ts, "GET", "/api/v1/analytics/overdue", nil, http.StatusOK)
	items := rep["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 overdue item, got %d", len(items))
	}
}

func TestAuditLog(t *testing.T) {
	ts, _, _ := newTestServer(t)
	asSam := map[string]string{
		"X-Huistaak-Member": "1",   // member id created below
		"X-Huistaak-Source": "web", // not yet created; header applied anyway
	}

	m := do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "Sam", "color": "#ff0000"},
		http.StatusCreated, asSam)
	memberID := int64(m["id"].(float64))
	asSam["X-Huistaak-Member"] = itoa(memberID)

	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Audit task", "type": "recurring", "recurrence_type": "interval",
		"interval_value": 1, "interval_unit": "day",
	}, http.StatusCreated, asSam)
	next := task["next_instance"].(map[string]any)
	instID := int64(next["id"].(float64))
	do(t, ts, "POST", "/api/v1/instances/"+itoa(instID)+"/complete",
		map[string]any{"member_id": memberID}, http.StatusOK, asSam)

	shopping := do(t, ts, "POST", "/api/v1/shopping", map[string]any{"name": "Bread"},
		http.StatusCreated, asSam)
	do(t, ts, "POST", "/api/v1/shopping/"+itoa(int64(shopping["id"].(float64)))+"/check", map[string]any{},
		http.StatusOK, asSam)
	do(t, ts, "DELETE", "/api/v1/shopping/"+itoa(int64(shopping["id"].(float64))), nil,
		http.StatusNoContent, asSam)

	// Member with no member header -> source defaults to "web", member_id nil.
	do(t, ts, "PATCH", "/api/v1/members/"+itoa(memberID), map[string]any{"color": "#00ff00"}, http.StatusOK)

	// Source header without a member (Home Assistant with no default member).
	do(t, ts, "POST", "/api/v1/shopping", map[string]any{"name": "Milk"},
		http.StatusCreated, map[string]string{"X-Huistaak-Source": "home-assistant"})
	newest := doList(t, ts, "GET", "/api/v1/audit?limit=1", http.StatusOK)[0]
	if newest["source"] != "home-assistant" || newest["member_id"] != nil {
		t.Fatalf("source-only request should be logged as home-assistant without member: %v", newest)
	}

	audit := doList(t, ts, "GET", "/api/v1/audit?limit=50", http.StatusOK)
	if len(audit) < 7 {
		t.Fatalf("expected >=7 audit entries, got %d: %v", len(audit), audit)
	}

	// Newest first: shopping delete, then uncheck... walk and collect actions.
	var actions []string
	var sources []string
	var attributed []any
	for _, e := range audit {
		actions = append(actions, e["action"].(string))
		sources = append(sources, e["source"].(string))
		attributed = append(attributed, e["member_id"])
	}
	// The last (oldest) entry must be member create, attributed to Sam.
	if actions[len(actions)-1] != "create" || attributed[len(attributed)-1] == nil {
		t.Fatalf("oldest entry should be attributed member create, got %v", audit[len(audit)-1])
	}
	// All but the PATCH (no header) should be attributed to Sam.
	patchCount := 0
	for i, e := range audit {
		if e["action"].(string) == "update" && e["entity_type"].(string) == "member" {
			patchCount++
			if e["member_id"] != nil {
				t.Fatalf("member update without header should be anonymous: %v", e)
			}
		} else if sources[i] != "web" && sources[i] != "home-assistant" {
			t.Fatalf("expected source web, got %v", e)
		}
	}
	if patchCount != 1 {
		t.Fatalf("expected exactly 1 member update entry, got %d", patchCount)
	}

	// Filter by entity type.
	shopAudit := doList(t, ts, "GET", "/api/v1/audit?entity_type=shopping", http.StatusOK)
	if len(shopAudit) != 4 { // create, check, delete, create (Milk)
		t.Fatalf("expected 3 shopping entries, got %d", len(shopAudit))
	}

	// Filter by member.
	samAudit := doList(t, ts, "GET", "/api/v1/audit?member_id="+itoa(memberID), http.StatusOK)
	for _, e := range samAudit {
		if e["member_id"] == nil || int64(e["member_id"].(float64)) != memberID {
			t.Fatalf("filter leaked wrong member: %v", e)
		}
	}
}

func TestAutoAssignment(t *testing.T) {
	ts, _, _ := newTestServer(t)

	// Members get IDs 1, 2, 3.
	do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "A"}, http.StatusCreated)
	do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "B"}, http.StatusCreated)
	do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "C"}, http.StatusCreated)

	complete := func(instanceID int64, memberID int64) map[string]any {
		return do(t, ts, "POST", "/api/v1/instances/"+itoa(instanceID)+"/complete",
			map[string]any{"member_id": memberID}, http.StatusOK)
	}
	nextAssignee := func(taskID string) int64 {
		task := do(t, ts, "GET", "/api/v1/tasks/"+taskID, nil, http.StatusOK)
		next := task["next_instance"].(map[string]any)
		if next["assignee_id"] == nil {
			t.Fatalf("expected auto-assigned instance, got %v", next)
		}
		return int64(next["assignee_id"].(float64))
	}

	// rotate: starts at lowest ID, then cycles.
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Rotate", "type": "recurring", "recurrence_type": "interval",
		"interval_value": 1, "interval_unit": "day", "assign_mode": "rotate",
	}, http.StatusCreated)
	taskID := itoa(int64(task["id"].(float64)))
	inst1 := int64(task["next_instance"].(map[string]any)["id"].(float64))
	if got := nextAssignee(taskID); got != 1 {
		t.Fatalf("rotate first assignee = %d, want 1", got)
	}
	complete(inst1, 2)
	if got := nextAssignee(taskID); got != 2 {
		t.Fatalf("rotate second assignee = %d, want 2", got)
	}
	inst2 := nextAssignee(taskID) // not the id; refetch properly below
	taskNow := do(t, ts, "GET", "/api/v1/tasks/"+taskID, nil, http.StatusOK)
	inst2 = int64(taskNow["next_instance"].(map[string]any)["id"].(float64))
	complete(inst2, 1)
	if got := nextAssignee(taskID); got != 3 {
		t.Fatalf("rotate third assignee = %d, want 3", got)
	}
	taskNow = do(t, ts, "GET", "/api/v1/tasks/"+taskID, nil, http.StatusOK)
	inst3 := int64(taskNow["next_instance"].(map[string]any)["id"].(float64))
	complete(inst3, 3)
	if got := nextAssignee(taskID); got != 1 {
		t.Fatalf("rotate wraps around: got %d, want 1", got)
	}

	// least: member with fewest completions of this task wins (ties -> lowest ID).
	task = do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Least", "type": "recurring", "recurrence_type": "interval",
		"interval_value": 1, "interval_unit": "day", "assign_mode": "least",
	}, http.StatusCreated)
	taskID = itoa(int64(task["id"].(float64)))
	inst1 = int64(task["next_instance"].(map[string]any)["id"].(float64))
	if got := nextAssignee(taskID); got != 1 {
		t.Fatalf("least first assignee = %d, want 1 (all zero, lowest id)", got)
	}
	complete(inst1, 3) // C now has 1 completion of this task
	if got := nextAssignee(taskID); got != 1 {
		t.Fatalf("least second assignee = %d, want 1 (A and B still at 0)", got)
	}
	taskNow = do(t, ts, "GET", "/api/v1/tasks/"+taskID, nil, http.StatusOK)
	inst2 = int64(taskNow["next_instance"].(map[string]any)["id"].(float64))
	complete(inst2, 1) // A now has 1
	if got := nextAssignee(taskID); got != 2 {
		t.Fatalf("least third assignee = %d, want 2 (B still at 0)", got)
	}

	// random: assignee must be one of the members.
	task = do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Random", "type": "single", "assign_mode": "random",
	}, http.StatusCreated)
	got := int64(task["next_instance"].(map[string]any)["assignee_id"].(float64))
	if got < 1 || got > 3 {
		t.Fatalf("random assignee %d out of member range", got)
	}

	// manual: fixed assignee wins.
	task = do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Manual", "type": "single", "assign_mode": "manual", "assignee_id": 2,
	}, http.StatusCreated)
	if got := int64(task["next_instance"].(map[string]any)["assignee_id"].(float64)); got != 2 {
		t.Fatalf("manual assignee = %d, want 2", got)
	}

	// manual without assignee (anyone) stays unassigned.
	task = do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Anyone", "type": "single", "assign_mode": "manual",
	}, http.StatusCreated)
	if task["next_instance"].(map[string]any)["assignee_id"] != nil {
		t.Fatalf("manual without assignee should be nil: %v", task["next_instance"])
	}
}

func TestTaskEditing(t *testing.T) {
	ts, _, _ := newTestServer(t)
	m := do(t, ts, "POST", "/api/v1/members", map[string]any{"name": "Sam"}, http.StatusCreated)
	memberID := int64(m["id"].(float64))

	// Create a recurring interval task with assignee.
	task := do(t, ts, "POST", "/api/v1/tasks", map[string]any{
		"title": "Vacuum", "type": "recurring", "recurrence_type": "interval",
		"interval_value": 3, "interval_unit": "day", "assignee_id": memberID,
	}, http.StatusCreated)
	taskID := itoa(int64(task["id"].(float64)))

	// Rename only: recurrence fields and assignee must survive.
	patched := do(t, ts, "PATCH", "/api/v1/tasks/"+taskID, map[string]any{"title": "Vacuum living room"}, http.StatusOK)
	if patched["title"] != "Vacuum living room" {
		t.Fatalf("title not updated: %v", patched)
	}
	if patched["assignee_id"].(float64) != float64(memberID) {
		t.Fatalf("assignee lost on partial patch: %v", patched)
	}
	if patched["recurrence_type"] != "interval" {
		t.Fatalf("recurrence lost on partial patch: %v", patched)
	}

	// Clear the assignee with explicit null.
	patched = do(t, ts, "PATCH", "/api/v1/tasks/"+taskID, map[string]any{"assignee_id": nil}, http.StatusOK)
	if patched["assignee_id"] != nil {
		t.Fatalf("assignee not cleared: %v", patched)
	}

	// Change the due date of the pending instance.
	newDue := fixedNow.Add(48 * time.Hour).Format(time.RFC3339)
	patched = do(t, ts, "PATCH", "/api/v1/tasks/"+taskID, map[string]any{"due_at": newDue}, http.StatusOK)
	next := patched["next_instance"].(map[string]any)
	gotDue, _ := time.Parse(time.RFC3339, next["due_at"].(string))
	wantDue, _ := time.Parse(time.RFC3339, newDue)
	if !gotDue.Equal(wantDue) {
		t.Fatalf("due_at not applied: %v, want %v", gotDue, wantDue)
	}

	// Switch recurring -> single: recurrence fields must be dropped.
	patched = do(t, ts, "PATCH", "/api/v1/tasks/"+taskID, map[string]any{"type": "single"}, http.StatusOK)
	if patched["type"] != "single" || patched["recurrence_type"] != nil || patched["cron"] != nil {
		t.Fatalf("recurrence not cleared on switch to single: %v", patched)
	}
	if patched["next_instance"] == nil {
		t.Fatal("single task should keep its pending instance")
	}

	// Switch back to recurring interval.
	patched = do(t, ts, "PATCH", "/api/v1/tasks/"+taskID, map[string]any{
		"type": "recurring", "recurrence_type": "interval", "interval_value": 2, "interval_unit": "week",
	}, http.StatusOK)
	if patched["recurrence_type"] != "interval" {
		t.Fatalf("switch back to recurring failed: %v", patched)
	}
	next = patched["next_instance"].(map[string]any)
	gotDue, _ = time.Parse(time.RFC3339, next["due_at"].(string))
	wantDue = fixedNow.AddDate(0, 0, 14) // recomputed from now + 2 weeks
	if !gotDue.Equal(wantDue) {
		t.Fatalf("interval recomputation wrong: %v, want %v", gotDue, wantDue)
	}
}
