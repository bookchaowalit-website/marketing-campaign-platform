package service

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestOAuthStateIsValidOnlyForTheAttemptItWasMadeFor(t *testing.T) {
	states := NewOAuthStates(uuid.NewString())
	now := time.Now()
	states.now = func() time.Time { return now }
	state, err := states.Issue("user", "org", "tiktok")
	if err != nil {
		t.Fatal(err)
	}
	if err := states.Verify(state, "user", "org", "tiktok"); err != nil {
		t.Fatalf("own state: %v", err)
	}
	for name, check := range map[string][4]string{
		"another user":         {state, "other", "org", "tiktok"},
		"another organization": {state, "user", "other", "tiktok"},
		"another platform":     {state, "user", "org", "facebook"},
		"empty":                {"", "user", "org", "tiktok"},
		"old constant":         {"random-state", "user", "org", "tiktok"},
		"later expiry":         {"9" + state, "user", "org", "tiktok"},
	} {
		if err := states.Verify(check[0], check[1], check[2], check[3]); !errors.Is(err, ErrInvalidOAuthState) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := NewOAuthStates(uuid.NewString()).Verify(state, "user", "org", "tiktok"); !errors.Is(err, ErrInvalidOAuthState) {
		t.Errorf("another key: got %v", err)
	}
	now = now.Add(oauthStateLifetime)
	if err := states.Verify(state, "user", "org", "tiktok"); !errors.Is(err, ErrInvalidOAuthState) {
		t.Errorf("expired: got %v", err)
	}
}
