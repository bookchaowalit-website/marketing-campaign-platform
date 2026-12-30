package http

import (
	"net/http"
	"testing"
)

func TestSendingOverHTTPNeedsAnApproval(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newTenant(t, "approval")
	later := map[string]any{"account_id": x.ids["social-account"], "scheduled_time": "2027-01-01T09:00:00Z"}
	for path, body := range map[string]any{
		"/api/v1/email/campaigns/" + x.ids["email-draft"] + "/send":         nil,
		"/api/v1/email/campaigns/" + x.ids["email-waiting"] + "/send":       nil,
		"/api/v1/sms/campaigns/" + x.ids["sms-draft"] + "/send":             nil,
		"/api/v1/sms/campaigns/" + x.ids["sms-waiting"] + "/send":           nil,
		"/api/v1/social-pub/posts/" + x.ids["publish-draft"] + "/publish":   nil,
		"/api/v1/social-pub/posts/" + x.ids["publish-waiting"] + "/publish": nil,
		"/api/v1/social/posts/" + x.ids["post-draft"] + "/schedule":         later,
		"/api/v1/social/posts/" + x.ids["post-waiting"] + "/schedule":       later,
	} {
		before := api.fingerprint(t)
		if r := api.request(t, http.MethodPost, path, x.bearer, body); r.Code != http.StatusConflict {
			t.Errorf("%s: got %d, want 409: %s", path, r.Code, r.Body)
		}
		if changed := changedTables(before, api.fingerprint(t)); len(changed) > 0 {
			t.Errorf("%s changed %v", path, changed)
		}
	}
}

// Everybody in these tests has the global admin role, so only the role in the
// organization can refuse them.
func TestOnlyAnOwnerOrAdminOfTheOrganizationDecides(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newTenant(t, "roles")
	member := api.newUser(t, "roles-member")
	api.exec(t, `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'member')`, x.org, member.user)
	for _, path := range []string{
		"/api/v1/email/campaigns/" + x.ids["email-waiting"], "/api/v1/sms/campaigns/" + x.ids["sms-waiting"],
		"/api/v1/social-pub/posts/" + x.ids["publish-waiting"], "/api/v1/social/posts/" + x.ids["post-waiting"],
		"/api/v1/unified-campaigns/" + x.ids["unified"],
	} {
		for step, body := range map[string]any{"approve": nil, "reject": map[string]any{"reason": "no"}} {
			if r := api.request(t, http.MethodPost, path+"/"+step, member.bearer, body); r.Code != http.StatusForbidden {
				t.Errorf("%s/%s: got %d, want 403: %s", path, step, r.Code, r.Body)
			}
		}
		if r := api.request(t, http.MethodPost, path+"/approve", x.bearer, nil); r.Code != http.StatusOK {
			t.Errorf("%s: the owner got %d %s", path, r.Code, r.Body)
		}
	}
	for bearer, want := range map[string]bool{x.bearer: true, member.bearer: false} {
		for _, path := range []string{"/api/v1/email/campaigns", "/api/v1/sms/campaigns"} {
			if got := decode(t, api.request(t, http.MethodGet, path, bearer, nil).Body.Bytes())["can_approve"]; got != want {
				t.Errorf("%s: can_approve is %v, want %v", path, got, want)
			}
		}
	}

	// An approved plan that is edited waits for a new approval.
	plan := "/api/v1/unified-campaigns/" + x.ids["unified"]
	if r := api.request(t, http.MethodPut, plan, x.bearer, map[string]any{"name": "Same", "channel_category": "online", "channel": "email", "budget": 77}); r.Code != http.StatusOK {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if n := api.count(t, `SELECT COUNT(*) FROM unified_campaignes WHERE id = $1 AND approval_status = 'pending' AND approved_by IS NULL AND approved_at IS NULL`, x.ids["unified"]); n != 1 {
		t.Error("the edited plan is still approved")
	}
}

func TestCampaignInputOverHTTP(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newEmptyTenant(t, "input")
	for name, c := range map[string]struct {
		extra map[string]any
		code  int
	}{
		"plain":           {nil, http.StatusCreated},
		"complete":        {map[string]any{"utm_source": "newsletter", "utm_medium": "email", "utm_campaign": "coffee_202701_launch", "planned_budget": 1500.5}, http.StatusCreated},
		"upper case":      {map[string]any{"utm_source": "News", "utm_medium": "email", "utm_campaign": "coffee_202701_launch"}, http.StatusBadRequest},
		"negative budget": {map[string]any{"planned_budget": -1}, http.StatusBadRequest},
	} {
		body := map[string]any{"name": name, "subject": "Hello"}
		for key, value := range c.extra {
			body[key] = value
		}
		r := api.request(t, http.MethodPost, "/api/v1/email/campaigns", x.bearer, body)
		if r.Code != c.code {
			t.Errorf("%s: got %d, want %d: %s", name, r.Code, c.code, r.Body)
		}
		if name == "plain" && decode(t, r.Body.Bytes())["planned_budget"] != 0.0 {
			t.Errorf("the planned budget does not start at 0: %s", r.Body)
		}
	}
	// A campaign without list or content cannot be submitted.
	id := decode(t, api.request(t, http.MethodPost, "/api/v1/email/campaigns", x.bearer, map[string]any{"name": "Empty", "subject": "Hello"}).Body.Bytes())["id"].(string)
	if r := api.request(t, http.MethodPost, "/api/v1/email/campaigns/"+id+"/submit", x.bearer, nil); r.Code != http.StatusBadRequest {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	if r := api.request(t, http.MethodPost, "/api/v1/sms/campaigns", x.bearer, map[string]any{"name": "Text", "message_template": "Hi", "scheduled_at": "tomorrow"}); r.Code != http.StatusBadRequest {
		t.Errorf("a wrong time: %d %s", r.Code, r.Body)
	}
}
