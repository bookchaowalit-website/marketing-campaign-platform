package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// A failed call must not show the app secret that travels in the address.
func TestFailedPlatformCallsHideTheirSecrets(t *testing.T) {
	secret := uuid.NewString()
	facebook := NewFacebookClient("app", secret)
	facebook.baseURL = "http://127.0.0.1:1"
	_, _, _, err := facebook.ExchangeCode("the-code")
	if err == nil || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "the-code") {
		t.Errorf("facebook: %v", err)
	}
	if err := withoutURL(context.Canceled); err != context.Canceled {
		t.Errorf("other errors must stay as they are: %v", err)
	}
}
