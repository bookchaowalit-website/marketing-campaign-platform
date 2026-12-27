package http

import (
	"net/http"
	"testing"
)

func TestDashboardShowsOnlyRecordedFigures(t *testing.T) {
	api := newIsolationAPI(t)
	x, other := api.newEmptyTenant(t, "dash"), api.newEmptyTenant(t, "other")
	get := func() map[string]any {
		return decode(t, api.request(t, http.MethodGet, "/api/v1/dashboard", x.bearer, nil).Body.Bytes())
	}

	empty := get()
	if empty["total_revenue"] != 0.0 || empty["revenue_recorded"] != false || len(empty["top_channels"].([]any)) != 0 || len(empty["by_type"].([]any)) != 0 {
		t.Errorf("an organization without campaigns got figures: %v", empty)
	}

	campaign := `INSERT INTO campaigns (organization_id, user_id, name, type, status, spent, clicks, conversions, start_date) VALUES ($1, $2, 'c', $3, 'active', $4, $5, $6, NOW())`
	api.exec(t, campaign, x.org, x.user, "Email", 100, 30, 3)
	api.exec(t, campaign, x.org, x.user, "SEO", 0, 50, 2)
	api.exec(t, campaign, other.org, other.user, "SEM", 999, 999, 999)
	got := get()
	if got["total_spend"] != 100.0 || got["total_revenue"] != 0.0 || got["revenue_recorded"] != false || got["roi"] != 0.0 {
		t.Errorf("revenue must stay unknown until it is recorded: %v", got)
	}

	api.exec(t, `INSERT INTO unified_campaignes (organization_id, name, channel_category, channel, status, spent, clicks, conversions, revenue) VALUES ($1, 'u', 'online', 'email', 'draft', 100, 20, 5, 500)`, x.org)
	got = get()
	for field, want := range map[string]any{
		"total_campaigns": 3.0, "active_campaigns": 2.0, "total_spend": 200.0, "total_revenue": 500.0,
		"revenue_recorded": true, "roi": 150.0, "conversion_rate": 10.0,
	} {
		if got[field] != want {
			t.Errorf("%s: got %v, want %v", field, got[field], want)
		}
	}
	first := got["by_type"].([]any)[0].(map[string]any)
	if first["name"] != "Email" || first["clicks"] != 50.0 || first["conversions"] != 8.0 || first["spend"] != 200.0 {
		t.Errorf("both kinds of email campaign belong together: %v", got["by_type"])
	}
	if share := got["top_channels"].([]any)[0].(map[string]any)["value"]; share != 50.0 {
		t.Errorf("share of the clicks: got %v, want 50", share)
	}
}
