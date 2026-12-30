package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// signUp registers through the API and returns the new user as a tenant.
func (api *isolationAPI) signUp(t *testing.T, name string) (*tenant, *httptest.ResponseRecorder) {
	t.Helper()
	result := api.request(t, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"email": name + "@example.test", "password": uuid.NewString(), "full_name": name,
	})
	var response struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return &tenant{marker: name, user: response.User.ID, bearer: response.Token}, result
}

func TestRegistrationCreatesAnOrganization(t *testing.T) {
	api := newIsolationAPI(t)
	alpha, first := api.signUp(t, "alpha")
	beta, second := api.signUp(t, "beta")
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("got %d %s and %d %s", first.Code, first.Body, second.Code, second.Body)
	}
	for _, x := range []*tenant{alpha, beta} {
		if err := api.db.QueryRow(`SELECT o.id FROM organizations o JOIN organization_members m ON m.organization_id = o.id
			WHERE m.user_id = $1 AND m.role = 'owner' AND m.is_active AND o.name = $2`, x.user, x.marker).Scan(&x.org); err != nil {
			t.Fatalf("%s owns no organization: %v", x.marker, err)
		}
	}
	if alpha.org == beta.org {
		t.Fatal("two users share an organization")
	}

	created := api.request(t, http.MethodPost, "/api/v1/campaigns", alpha.bearer, map[string]any{
		"name": "Autumn launch", "type": "Email", "budget": 10, "start_date": "2026-11-01",
		// The server must ignore an organization that the client names.
		"organization_id": beta.org,
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("got %d %s", created.Code, created.Body)
	}
	if api.count(t, `SELECT COUNT(*) FROM campaigns WHERE organization_id = $1`, alpha.org) != 1 {
		t.Error("the campaign is not in the organization of the user who made it")
	}
	if list := api.request(t, http.MethodGet, "/api/v1/campaigns", beta.bearer, nil); strings.Contains(list.Body.String(), "Autumn launch") {
		t.Error("LEAK: the other user sees the campaign")
	}
}

func TestRegistrationIsAllOrNothing(t *testing.T) {
	for _, table := range []string{"organizations", "organization_members"} {
		t.Run(table, func(t *testing.T) {
			api := newIsolationAPI(t)
			// Every new row in the table is refused from now on.
			api.exec(t, `ALTER TABLE `+table+` ADD CONSTRAINT refuse_all CHECK (false) NOT VALID`)
			before := api.fingerprint(t)
			if _, result := api.signUp(t, "alpha"); result.Code != http.StatusInternalServerError {
				t.Errorf("got %d, want 500", result.Code)
			}
			if changed := changedTables(before, api.fingerprint(t)); len(changed) > 0 {
				t.Errorf("a failed registration left rows in %v", changed)
			}
		})
	}
}

func TestNoActiveOrganizationIsRefusedEverywhere(t *testing.T) {
	api := newIsolationAPI(t)
	never := api.newUser(t, "never-a-member")
	removed := api.newEmptyTenant(t, "removed")
	closed := api.newEmptyTenant(t, "closed")
	for _, x := range []*tenant{removed, closed} {
		if got := api.request(t, http.MethodGet, "/api/v1/campaigns", x.bearer, nil).Code; got != http.StatusOK {
			t.Fatalf("an active member got %d", got)
		}
	}
	api.exec(t, `UPDATE organization_members SET is_active = false WHERE user_id = $1`, removed.user)
	api.exec(t, `UPDATE organizations SET is_active = false WHERE id = $1`, closed.org)

	before := api.fingerprint(t)
	for _, route := range api.engine.Routes() {
		key := route.Method + " " + route.Path
		if publicRoutes[key] {
			continue
		}
		path := pathParameter.ReplaceAllString(route.Path, uuid.NewString())
		for _, x := range []*tenant{never, removed, closed} {
			if got := api.request(t, route.Method, path, x.bearer, map[string]any{}).Code; got != http.StatusForbidden {
				t.Errorf("%s as %s: got %d, want 403", key, x.marker, got)
			}
		}
	}
	if changed := changedTables(before, api.fingerprint(t)); len(changed) > 0 {
		t.Errorf("refused requests changed %v", changed)
	}
}
