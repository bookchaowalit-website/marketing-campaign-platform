package http

import (
	"net/http"
	"strings"
	"testing"
)

func TestNotificationsOverHTTP(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newEmptyTenant(t, "bell")
	colleague := api.newUser(t, "bell-colleague")
	api.exec(t, `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'member')`, x.org, colleague.user)
	first := api.insert(t, x, "first", "notifications", row{"user_id": x.user, "type": "sent", "link": "/sms"})
	api.insert(t, x, "second", "notifications", row{"user_id": x.user, "type": "failed", "link": "/sms"})

	unread := func(bearer string, want float64) {
		t.Helper()
		if got := decode(t, api.request(t, http.MethodGet, "/api/v1/notifications/unread-count", bearer, nil).Body.Bytes())["unread_count"]; got != want {
			t.Errorf("unread: got %v, want %v", got, want)
		}
	}
	unread(x.bearer, 2)

	// A colleague in the same organization has their own, and cannot touch these.
	unread(colleague.bearer, 0)
	if r := api.request(t, http.MethodGet, "/api/v1/notifications", colleague.bearer, nil); strings.TrimSpace(r.Body.String()) != `{"notifications":[]}` {
		t.Errorf("the colleague sees %s", r.Body)
	}
	if r := api.request(t, http.MethodPost, "/api/v1/notifications/"+first+"/read", colleague.bearer, nil); r.Code != http.StatusNotFound {
		t.Errorf("the colleague marked it as read: %d", r.Code)
	}
	if r := api.request(t, http.MethodPost, "/api/v1/notifications/read-all", colleague.bearer, nil); r.Code != http.StatusNoContent {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	unread(x.bearer, 2)

	for range 2 { // again is harmless
		if r := api.request(t, http.MethodPost, "/api/v1/notifications/"+first+"/read", x.bearer, nil); r.Code != http.StatusNoContent {
			t.Errorf("%d %s", r.Code, r.Body)
		}
		unread(x.bearer, 1)
	}
	if r := api.request(t, http.MethodPost, "/api/v1/notifications/read-all", x.bearer, nil); r.Code != http.StatusNoContent {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	unread(x.bearer, 0)
	if list := decode(t, api.request(t, http.MethodGet, "/api/v1/notifications", x.bearer, nil).Body.Bytes())["notifications"].([]any); len(list) != 2 {
		t.Errorf("read ones must stay in the list, got %d", len(list))
	}
}
