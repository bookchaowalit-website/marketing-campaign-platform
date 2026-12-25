package http

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// A connection can be finished only by the user and organization that started it.
// Nothing here may reach a platform: every refused call stops before the exchange,
// and the accepted one goes to a proxy address where nothing listens.
func TestOAuthConnection(t *testing.T) {
	t.Setenv("TIKTOK_APP_ID", uuid.NewString())
	t.Setenv("TIKTOK_APP_SECRET", uuid.NewString())
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	api := newIsolationAPI(t)
	owner, other := api.newEmptyTenant(t, "owner"), api.newEmptyTenant(t, "other")

	start := func(x *tenant, path string) string {
		t.Helper()
		// The state in the request is what an attacker would choose.
		response := api.request(t, http.MethodGet, path+"?state=chosen", x.bearer, nil)
		var body struct {
			URL string `json:"oauth_url"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, response.Code, response.Body)
		}
		parsed, err := url.Parse(body.URL)
		if err != nil {
			t.Fatal(err)
		}
		state := parsed.Query().Get("state")
		if state == "" || state == "chosen" || state == "random-state" {
			t.Fatalf("%s: predictable state %q", path, state)
		}
		return state
	}
	const invalid = "not valid or has expired"

	finish := map[string]func(state string) (int, string){
		"callback": func(state string) (int, string) {
			r := api.request(t, http.MethodGet, "/api/v1/integrations/oauth/tiktok/callback?code=c&state="+url.QueryEscape(state), owner.bearer, nil)
			return r.Code, r.Body.String()
		},
		"connect": func(state string) (int, string) {
			r := api.request(t, http.MethodPost, "/api/v1/integrations/connect", owner.bearer, map[string]any{"platform": "tiktok", "authorization_code": "c", "state": state})
			return r.Code, r.Body.String()
		},
		"social connect": func(state string) (int, string) {
			r := api.request(t, http.MethodPost, "/api/v1/social-pub/connect", owner.bearer, map[string]any{"platform": "facebook", "code": "c", "state": state})
			return r.Code, r.Body.String()
		},
	}
	for name, call := range finish {
		path := "/api/v1/integrations/oauth/tiktok"
		if name == "social connect" {
			path = "/api/v1/social-pub/oauth/facebook"
		}
		for _, state := range []string{"", "random-state", start(other, path)} {
			if code, body := call(state); code != http.StatusBadRequest {
				t.Errorf("%s accepted state %q: %d %s", name, state, code, body)
			}
		}
		if code, body := call(start(owner, path)); code != http.StatusInternalServerError || strings.Contains(body, invalid) {
			t.Errorf("%s refused the state of its own user: %d %s", name, code, body)
		}
	}
}
