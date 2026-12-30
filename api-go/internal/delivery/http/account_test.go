package http

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
)

func TestAccountChanges(t *testing.T) {
	api := newIsolationAPI(t)
	first, second := uuid.NewString(), uuid.NewString() // made up for this run
	r := api.request(t, http.MethodPost, "/api/v1/auth/register", "", map[string]any{"email": "me@example.test", "password": first, "full_name": "Old"})
	if r.Code >= 300 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	session := decode(t, r.Body.Bytes())
	bearer, refresh := session["token"].(string), session["refresh_token"]

	r = api.request(t, http.MethodPut, "/api/v1/auth/me", bearer, map[string]any{"full_name": " New Name ", "role": "owner", "email": "x@example.test"})
	if got := decode(t, r.Body.Bytes()); r.Code != http.StatusOK || got["full_name"] != "New Name" || got["email"] != "me@example.test" {
		t.Errorf("profile: %d %v", r.Code, got)
	}

	change := "/api/v1/auth/change-password"
	if r := api.request(t, http.MethodPost, change, bearer, map[string]any{"current_password": second, "new_password": second}); r.Code != http.StatusBadRequest {
		t.Errorf("wrong current password: %d %s", r.Code, r.Body)
	}
	r = api.request(t, http.MethodPost, change, bearer, map[string]any{"current_password": first, "new_password": second})
	if r.Code != http.StatusOK || decode(t, r.Body.Bytes())["refresh_token"] == refresh {
		t.Fatalf("change: %d %s", r.Code, r.Body)
	}
	if r := api.request(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{"refresh_token": refresh}); r.Code != http.StatusUnauthorized {
		t.Errorf("the other sessions must end: %d %s", r.Code, r.Body)
	}
	for word, want := range map[string]int{first: http.StatusUnauthorized, second: http.StatusOK} {
		if r := api.request(t, http.MethodPost, "/api/v1/auth/login", "", map[string]any{"email": "me@example.test", "password": word}); r.Code != want {
			t.Errorf("sign in: got %d, want %d", r.Code, want)
		}
	}
}

func TestTheDefaultAdminIsDisabled(t *testing.T) {
	api := newIsolationAPI(t)
	if n := api.count(t, `SELECT COUNT(*) FROM users WHERE email = 'admin@marketing.com' AND is_active`); n != 0 {
		t.Error("the admin whose password is public can still sign in")
	}
}

func TestClickLinksOnlyLeadWhereTheMailPoints(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newTenant(t, "click")
	api.exec(t, `UPDATE email_campaigns SET html_content = '<a href="https://shop.example/?a=1&amp;b=2">x</a>' WHERE id = $1`, x.ids["email-campaign"])
	api.exec(t, `UPDATE email_sends SET campaign_id = $1 WHERE id = $2`, x.ids["email-campaign"], x.ids["send"])
	for link, want := range map[string]int{
		"https://shop.example/?a=1&b=2":      http.StatusFound,
		"https://shop.example/":              http.StatusNotFound,
		"https://shop.example/?a=1&b=2.evil": http.StatusNotFound,
		"https://evil.example/":              http.StatusNotFound,
		"javascript:alert(1)":                http.StatusNotFound,
		"//evil.example":                     http.StatusNotFound,
		"":                                   http.StatusNotFound,
	} {
		r := api.request(t, http.MethodGet, "/api/v1/email/track/click?send_id="+x.ids["send"]+"&url="+url.QueryEscape(link), "", nil)
		if r.Code != want || (want == http.StatusFound && r.Header().Get("Location") != link) {
			t.Errorf("%q: got %d to %q, want %d", link, r.Code, r.Header().Get("Location"), want)
		}
	}
}

func TestAMailCountsEachPersonOnce(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newTenant(t, "count")
	campaign, send := x.ids["email-campaign"], x.ids["send"]
	link := "https://shop.example/"
	api.exec(t, `UPDATE email_campaigns SET html_content = $2, sent_count = 4, opened_count = 0, clicked_count = 0 WHERE id = $1`, campaign, `<a href="`+link+`">x</a>`)
	api.exec(t, `UPDATE email_sends SET campaign_id = $1, opened_at = NULL, clicked_at = NULL WHERE id = $2`, campaign, send)
	for i := 0; i < 3; i++ {
		api.request(t, http.MethodGet, "/api/v1/email/track/open?send_id="+send, "", nil)
		api.request(t, http.MethodGet, "/api/v1/email/track/click?send_id="+send+"&url="+url.QueryEscape(link), "", nil)
	}
	if n := api.count(t, `SELECT COUNT(*) FROM email_campaigns WHERE id = $1 AND opened_count = 1 AND clicked_count = 1 AND open_rate = 25 AND click_rate = 25`, campaign); n != 1 {
		t.Error("one person who opened three times must count once")
	}
	if n := api.count(t, `SELECT COUNT(*) FROM email_sends WHERE id = $1 AND status = 'clicked' AND opened_at IS NOT NULL`, send); n != 1 {
		t.Error("the send must be marked")
	}
	if n := api.count(t, `SELECT COUNT(*) FROM email_events WHERE campaign_id = $1 AND event_type = 'opened'`, campaign); n < 3 {
		t.Errorf("every open stays in the event list: %d", n)
	}
}
