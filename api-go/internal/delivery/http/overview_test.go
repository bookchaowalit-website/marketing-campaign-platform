package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The Marketing Hub cards read these names; other names show up as zero.
func TestMarketingOverviewUsesTheFieldNamesOfThePage(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newTenant(t, "overview")
	response := api.request(t, http.MethodGet, "/api/v1/reporting/overview", x.bearer, nil)
	var body map[string]map[string]float64
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("%v: %s", err, response.Body)
	}
	posts := float64(api.count(t, `SELECT COUNT(*) FROM social_posts WHERE organization_id = $1`, x.org))
	for section, want := range map[string]struct {
		field string
		count float64
	}{
		"email": {"total_subscribers", 1}, "social": {"total_posts", posts}, "landing_pages": {"total_pages", 1}, "influencers": {"total_influencers", 1},
	} {
		if got := body[section][want.field]; got == 0 || got != want.count {
			t.Errorf("%s.%s: got %v, want %v in %s", section, want.field, got, want.count, response.Body)
		}
	}
}
