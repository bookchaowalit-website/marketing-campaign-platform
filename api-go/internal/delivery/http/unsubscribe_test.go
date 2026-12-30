package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/google/uuid"
)

func TestUnsubscribeLinkOverHTTP(t *testing.T) {
	api := newIsolationAPI(t)
	x, other := api.newTenant(t, "leave"), api.newTenant(t, "stay")
	links, err := service.NewUnsubscribeLinks("", api.signingKey)
	if err != nil {
		t.Fatal(err)
	}
	link := func(org, subscriber, send string) string {
		signed, err := links.Sign(service.UnsubscribeTarget{OrganizationID: org, SubscriberID: subscriber, SendID: send})
		if err != nil {
			t.Fatal(err)
		}
		return "/api/v1/email/unsubscribe?token=" + signed
	}
	call := func(method, path, accept string) *httptest.ResponseRecorder {
		// What a mail program sends for one click: a form, no cookie, no login.
		request := httptest.NewRequest(method, path, strings.NewReader("List-Unsubscribe=One-Click"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Accept", accept)
		result := httptest.NewRecorder()
		api.engine.ServeHTTP(result, request)
		return result
	}
	status := func(owner *tenant) int {
		return api.count(t, `SELECT COUNT(*) FROM email_subscribers WHERE id = $1 AND status = 'unsubscribed'`, owner.ids["subscriber"])
	}
	good := link(x.org, x.ids["subscriber"], x.ids["send"])

	// Opening the link, as scanners do, changes nothing.
	page := call(http.MethodGet, good, "text/html")
	if to := page.Header().Get("Location"); page.Code != http.StatusSeeOther || !strings.HasPrefix(to, "https://app.example.test/unsubscribe?token=") {
		t.Errorf("GET: %d to %q", page.Code, to)
	}
	if r := call(http.MethodGet, good, "application/json"); r.Code != http.StatusOK || r.Body.String() != `{"unsubscribed":false}` {
		t.Errorf("GET as JSON: %d %s", r.Code, r.Body)
	}
	if status(x) != 0 || api.count(t, `SELECT COUNT(*) FROM email_suppressions`) != 0 {
		t.Fatal("a GET unsubscribed somebody")
	}

	for range 2 {
		if r := call(http.MethodPost, good, "*/*"); r.Code != http.StatusOK {
			t.Fatalf("POST: %d %s", r.Code, r.Body)
		}
	}
	if status(x) != 1 {
		t.Error("the person is not unsubscribed")
	}
	if n := api.count(t, `SELECT unsubscribed_count FROM email_campaigns WHERE id = $1`, x.ids["email-campaign-2"]); n != 1 {
		t.Errorf("unsubscribed_count is %d, want 1", n)
	}
	if r := call(http.MethodGet, good, "application/json"); r.Body.String() != `{"unsubscribed":true}` {
		t.Errorf("GET afterwards: %s", r.Body)
	}

	// Every bad link gets the same words, also one that is signed well but mixes two organizations.
	const answer = `{"error":"This unsubscribe link is not valid"}`
	for name, path := range map[string]string{
		"nothing signed":       "/api/v1/email/unsubscribe",
		"text":                 "/api/v1/email/unsubscribe?token=hello",
		"cut off":              good[:len(good)-4],
		"unknown person":       link(x.org, uuid.NewString(), x.ids["send"]),
		"another organization": link(x.org, other.ids["subscriber"], other.ids["send"]),
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if r := call(method, path, "application/json"); r.Code != http.StatusBadRequest || r.Body.String() != answer {
				t.Errorf("%s %s: %d %s", method, name, r.Code, r.Body)
			}
		}
	}
	// A mail of another organization in the link does not touch its numbers.
	if r := call(http.MethodPost, link(x.org, x.ids["subscriber"], other.ids["send"]), "*/*"); r.Code != http.StatusOK {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	if status(other) != 0 || api.count(t, `SELECT COALESCE(SUM(unsubscribed_count), 0) FROM email_campaigns WHERE organization_id = $1`, other.org) != 0 {
		t.Error("another organization was changed")
	}
}

func TestOnlyAnEmailAddressCanBeASubscriber(t *testing.T) {
	api := newIsolationAPI(t)
	x := api.newEmptyTenant(t, "address")
	for _, address := range []string{"nobody", "a@example.test, b@example.test", "A <a@example.test>"} {
		if r := api.request(t, http.MethodPost, "/api/v1/email/subscribers", x.bearer, map[string]any{"email": address}); r.Code != http.StatusBadRequest {
			t.Errorf("%q: %d %s", address, r.Code, r.Body)
		}
	}
	for _, address := range []string{"Ann@Example.test", " ann@example.test "} {
		if r := api.request(t, http.MethodPost, "/api/v1/email/subscribers", x.bearer, map[string]any{"email": address}); r.Code != http.StatusCreated {
			t.Errorf("%q: %d %s", address, r.Code, r.Body)
		}
	}
	if n := api.count(t, `SELECT COUNT(*) FROM email_subscribers`); n != 1 {
		t.Errorf("%d rows for one person", n)
	}
}
