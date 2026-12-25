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
	for section, field := range map[string]string{
		"email": "total_subscribers", "social": "total_posts", "landing_pages": "total_pages", "influencers": "total_influencers",
	} {
		if body[section][field] != 1 {
			t.Errorf("%s.%s: got %v, want 1 in %s", section, field, body[section][field], response.Body)
		}
	}
}
