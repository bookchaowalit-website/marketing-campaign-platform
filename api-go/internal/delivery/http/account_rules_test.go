package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type session struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}

// call makes a request that must answer with the status, and reads the answer into out.
func (api *isolationAPI) call(t *testing.T, status int, method, path, bearer string, body, out any) {
	t.Helper()
	result := api.request(t, method, path, bearer, body)
	if result.Code != status {
		t.Fatalf("%s %s: status %d, want %d", method, path, result.Code, status)
	}
	if out != nil {
		if err := json.Unmarshal(result.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestANewPasswordEndsEveryOtherSessionAtOnce(t *testing.T) {
	api := newIsolationAPI(t)
	email, first, second, third := "reader@example.test", uuid.NewString(), uuid.NewString(), uuid.NewString()
	var here, elsewhere, changed session
	api.call(t, 201, "POST", "/api/v1/auth/register", "", map[string]any{"email": email, "password": first, "full_name": "Reader"}, &here)
	api.call(t, 200, "POST", "/api/v1/auth/login", "", map[string]any{"email": email, "password": first}, &elsewhere)

	api.call(t, 200, "POST", "/api/v1/auth/change-password", here.Token, map[string]any{"current_password": first, "new_password": second}, &changed)
	for _, old := range []string{here.Token, elsewhere.Token} {
		api.call(t, http.StatusUnauthorized, "GET", "/api/v1/auth/me", old, nil, nil)
	}
	api.call(t, 200, "GET", "/api/v1/auth/me", changed.Token, nil, nil)

	api.call(t, 200, "POST", "/api/v1/auth/forgot-password", "", map[string]any{"email": email}, nil)
	var reset string
	if err := api.db.QueryRow(`SELECT token FROM password_reset_tokens`).Scan(&reset); err != nil {
		t.Fatal(err)
	}
	api.call(t, 200, "POST", "/api/v1/auth/reset-password", "", map[string]any{"token": reset, "new_password": third}, nil)
	api.call(t, http.StatusUnauthorized, "GET", "/api/v1/auth/me", changed.Token, nil, nil)
	var after session
	api.call(t, 200, "POST", "/api/v1/auth/login", "", map[string]any{"email": email, "password": third}, &after)
	api.call(t, 200, "GET", "/api/v1/auth/me", after.Token, nil, nil)
}

func TestASwitchedOffAccountGetsNothingNew(t *testing.T) {
	api := newIsolationAPI(t)
	var here session
	api.call(t, 201, "POST", "/api/v1/auth/register", "", map[string]any{"email": "off@example.test", "password": uuid.NewString(), "full_name": "Off"}, &here)
	api.exec(t, `UPDATE users SET is_active = FALSE`)
	api.call(t, http.StatusUnauthorized, "POST", "/api/v1/auth/refresh", "", map[string]any{"refresh_token": here.RefreshToken}, nil)
	api.call(t, http.StatusUnauthorized, "GET", "/api/v1/auth/me", here.Token, nil, nil)
}

func TestAProfileChangeWritesOnlyTheName(t *testing.T) {
	api := newIsolationAPI(t)
	var here session
	api.call(t, 201, "POST", "/api/v1/auth/register", "", map[string]any{"email": "name@example.test", "password": uuid.NewString(), "full_name": "Before"}, &here)
	// Writing role or active state back from an earlier read could undo a change made meanwhile.
	api.exec(t, `CREATE FUNCTION refuse() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'written'; END $$ LANGUAGE plpgsql`)
	api.exec(t, `CREATE TRIGGER refuse BEFORE UPDATE OF role, is_active ON users FOR EACH ROW EXECUTE FUNCTION refuse()`)
	var user struct {
		FullName string `json:"full_name"`
	}
	api.call(t, 200, "PUT", "/api/v1/auth/me", here.Token, map[string]any{"full_name": "After"}, &user)
	if user.FullName != "After" {
		t.Errorf("name %q", user.FullName)
	}
}
