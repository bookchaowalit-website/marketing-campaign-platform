package http

import (
	"testing"
)

func TestBudgetTotalsComeFromTheStoredRows(t *testing.T) {
	api := newIsolationAPI(t)
	me := api.newEmptyTenant(t, "budget")
	type period struct {
		ID        string  `json:"id"`
		Allocated float64 `json:"total_allocated"`
		Spent     float64 `json:"total_spent"`
	}
	var month period
	api.call(t, 201, "POST", "/api/v1/budget/periods", me.bearer, map[string]any{
		"name": "This month", "period_type": "custom", "start_date": "2020-01-01", "end_date": "2099-12-31", "total_budget": 1000}, &month)
	var allocation struct {
		ID string `json:"id"`
	}
	api.call(t, 201, "POST", "/api/v1/budget/periods/"+month.ID+"/allocations", me.bearer,
		map[string]any{"channel": "email", "channel_category": "online", "allocated_amount": 400}, &allocation)
	api.call(t, 201, "POST", "/api/v1/budget/transactions", me.bearer, map[string]any{"channel": "email", "amount": 75}, nil)
	api.call(t, 201, "POST", "/api/v1/budget/transactions", me.bearer, map[string]any{"channel": "email", "amount": 25, "allocation_id": allocation.ID}, nil)

	var list struct {
		Periods []period `json:"periods"`
	}
	api.call(t, 200, "GET", "/api/v1/budget/periods", me.bearer, nil, &list)
	if len(list.Periods) != 1 || list.Periods[0].Allocated != 400 || list.Periods[0].Spent != 100 {
		t.Errorf("periods: %+v", list.Periods)
	}
}

func TestClearedCalendarFieldsAreSaved(t *testing.T) {
	api := newIsolationAPI(t)
	me := api.newTenant(t, "calendar")
	var event map[string]any
	api.call(t, 201, "POST", "/api/v1/calendar/events", me.bearer, map[string]any{
		"event_type": "custom", "title": "Launch", "description": "Notes", "channel": "email", "campaign_id": me.ids["unified"],
		"start_time": "2026-11-01T09:00:00Z", "end_time": "2026-11-02T09:00:00Z"}, &event)
	path := "/api/v1/calendar/events/" + event["id"].(string)
	api.call(t, 200, "PUT", path, me.bearer, map[string]any{"description": "", "channel": "", "campaign_id": "", "end_time": ""}, nil)
	var saved map[string]any
	api.call(t, 200, "GET", path, me.bearer, nil, &saved)
	for _, field := range []string{"description", "channel", "campaign_id", "end_time"} {
		if saved[field] != nil {
			t.Errorf("%s is still %v", field, saved[field])
		}
	}
	if saved["title"] != "Launch" {
		t.Errorf("title %v", saved["title"])
	}
}
