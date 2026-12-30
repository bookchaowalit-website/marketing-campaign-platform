package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

// signInFrom tries a random password, with the header that a caller can write itself.
func signInFrom(api *isolationAPI, email, forwarded string) int {
	body, _ := json.Marshal(LoginRequest{Email: email, Password: uuid.NewString()})
	r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(body))
	r.RemoteAddr = "172.18.0.5:4000" // the web server
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", forwarded)
	w := httptest.NewRecorder()
	api.engine.ServeHTTP(w, r)
	return w.Code
}

func TestAMadeUpAddressDoesNotAvoidTheSignInLimit(t *testing.T) {
	api := newIsolationAPI(t)
	last := 0
	for i := range 11 { // our proxy wrote down 203.0.113.9; what stands before it is the caller's own
		last = signInFrom(api, fmt.Sprintf("a%d@example.com", i), fmt.Sprintf("198.51.100.%d, 203.0.113.9", i))
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("the eleventh try answered %d", last)
	}
	if got := signInFrom(api, "b@example.com", "203.0.113.10"); got != http.StatusUnauthorized {
		t.Errorf("another address answered %d", got)
	}
}

func TestOneAccountIsLimitedFromManyAddresses(t *testing.T) {
	api := newIsolationAPI(t)
	last := 0
	for i := range 11 {
		last = signInFrom(api, "Person@example.com", fmt.Sprintf("203.0.113.%d", i))
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("the eleventh try answered %d", last)
	}
}

func TestNoOtherSiteMayReadTheAPI(t *testing.T) {
	api := newIsolationAPI(t)
	r := httptest.NewRequest("GET", "/health", nil)
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	api.engine.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("%d, allowed origin %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	api.db.Close()
	w = httptest.NewRecorder()
	api.engine.ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
	if w.Code != 503 {
		t.Errorf("without a database: %d", w.Code)
	}
}
