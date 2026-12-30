package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return out
}

func TestAddingAKnownSubscriberKeepsTheNameAndTheListCount(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newEmptyTenant(t, "again")
	list := decode(t, api.request(t, http.MethodPost, "/api/v1/email/lists", x.bearer, map[string]any{"name": "News"}).Body.Bytes())["id"]
	first := map[string]any{"email": "a@example.test", "first_name": "Ann", "last_name": "Lee", "list_ids": []any{list}}
	if r := api.request(t, http.MethodPost, "/api/v1/email/subscribers", x.bearer, first); r.Code >= 300 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	r := api.request(t, http.MethodPost, "/api/v1/email/subscribers", x.bearer, map[string]any{"email": "a@example.test", "list_ids": []any{list}})
	if r.Code >= 300 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if got := decode(t, r.Body.Bytes()); got["first_name"] != "Ann" || got["last_name"] != "Lee" {
		t.Errorf("the saved name was lost: %v", got)
	}
	if n := api.count(t, `SELECT COUNT(*) FROM email_subscribers WHERE first_name = 'Ann' AND last_name = 'Lee'`); n != 1 {
		t.Errorf("rows with the saved name: %d, want 1", n)
	}
	if n := api.count(t, `SELECT subscriber_count FROM email_lists WHERE id = $1`, list); n != 1 {
		t.Errorf("subscriber_count is %d, want 1", n)
	}
}

func TestEmailPageGetsBouncesAndABTests(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newEmptyTenant(t, "ab")
	var ids []any
	for _, name := range []string{"One", "Two"} {
		r := api.request(t, http.MethodPost, "/api/v1/email/campaigns", x.bearer, map[string]any{"name": name, "subject": name, "html_content": "x"})
		if r.Code >= 300 {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
		ids = append(ids, decode(t, r.Body.Bytes())["id"])
	}
	r := api.request(t, http.MethodPost, "/api/v1/email/ab-tests", x.bearer, map[string]any{"campaign_id_a": ids[0], "campaign_id_b": ids[1], "test_metric": "click_rate"})
	if r.Code != http.StatusCreated {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	complete := "/api/v1/email/ab-tests/" + decode(t, r.Body.Bytes())["id"].(string) + "/complete"
	if r := api.request(t, http.MethodPost, complete, x.bearer, nil); r.Code != http.StatusBadRequest {
		t.Errorf("a test without delivered mail got a winner: %d %s", r.Code, r.Body)
	}

	api.exec(t, `UPDATE email_campaigns SET status = 'sent', approved_at = NOW(), sent_count = 12, delivered_count = 10, bounced_count = 2, clicked_count = CASE WHEN id = $1 THEN 1 ELSE 5 END`, ids[0])
	campaigns := decode(t, api.request(t, http.MethodGet, "/api/v1/email/campaigns", x.bearer, nil).Body.Bytes())["campaigns"].([]any)
	if got := campaigns[0].(map[string]any)["bounced_count"]; got != 2.0 {
		t.Errorf("bounced_count: got %v, want 2", got)
	}
	if r := api.request(t, http.MethodPost, complete, x.bearer, nil); r.Code != http.StatusOK {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	test := decode(t, api.request(t, http.MethodGet, "/api/v1/email/ab-tests", x.bearer, nil).Body.Bytes())["ab_tests"].([]any)[0].(map[string]any)
	for field, want := range map[string]any{"campaign_name_a": "One", "campaign_name_b": "Two", "test_metric": "click_rate", "winner": "B"} {
		if test[field] != want {
			t.Errorf("%s: got %v, want %v", field, test[field], want)
		}
	}
}

func TestACampaignWithoutAProviderIsNotReportedAsSent(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newTenant(t, "send")
	t.Setenv("EMAIL_PROVIDER", "")
	t.Setenv("SMS_PROVIDER", "")
	for path, table := range map[string]string{
		"/api/v1/email/campaigns/" + x.ids["email-campaign"] + "/send": "email_campaigns",
		"/api/v1/sms/campaigns/" + x.ids["sms-campaign"] + "/send":     "sms_campaigns",
	} {
		if r := api.request(t, http.MethodPost, path, x.bearer, nil); r.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", path, r.Code, r.Body)
		}
		if n := api.count(t, `SELECT COUNT(*) FROM `+table+` WHERE status IN ('sending', 'sent', 'failed')`); n != 0 {
			t.Errorf("%s: %d campaigns count as sent although nothing was", table, n)
		}
	}
}
