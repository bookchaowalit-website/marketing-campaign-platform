package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestCheckSigningKey(t *testing.T) {
	for _, key := range []string{"", "short", "your-secret-key-change-in-production", "your-256-bit-secret-key-here-use-at-least-32-chars"} {
		if CheckSigningKey(key) == nil {
			t.Errorf("accepted %q", key)
		}
	}
	if err := CheckSigningKey(uuid.NewString()); err != nil {
		t.Error(err)
	}
}
