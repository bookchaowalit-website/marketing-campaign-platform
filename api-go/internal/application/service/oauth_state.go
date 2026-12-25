package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

const oauthStateLifetime = 10 * time.Minute

// ErrInvalidOAuthState means that a connection was not started by the caller,
// or was started too long ago.
var ErrInvalidOAuthState = errors.New("this connection request is not valid or has expired, start it again")

// OAuthStates makes and checks the state value of an OAuth connection. The value
// is signed for one user, organization and platform, so a code that somebody else
// obtained cannot be attached to the caller's organization.
type OAuthStates struct {
	key []byte
	now func() time.Time
}

// NewOAuthStates derives its own key, so a state is never valid as a login token.
func NewOAuthStates(secret string) *OAuthStates {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("oauth-state"))
	return &OAuthStates{key: mac.Sum(nil), now: time.Now}
}

// Issue returns a state for one connection attempt.
func (s *OAuthStates) Issue(userID, organizationID, platform string) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	expires := strconv.FormatInt(s.now().Add(oauthStateLifetime).Unix(), 10)
	random := base64.RawURLEncoding.EncodeToString(nonce)
	return expires + "." + random + "." + s.sign(expires, random, userID, organizationID, platform), nil
}

// Verify returns ErrInvalidOAuthState unless Issue made the state for the same
// user, organization and platform within the last ten minutes.
func (s *OAuthStates) Verify(state, userID, organizationID, platform string) error {
	parts := strings.Split(state, ".")
	if len(parts) != 3 || !hmac.Equal([]byte(parts[2]), []byte(s.sign(parts[0], parts[1], userID, organizationID, platform))) {
		return ErrInvalidOAuthState
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || s.now().Unix() >= expires {
		return ErrInvalidOAuthState
	}
	return nil
}

func (s *OAuthStates) sign(fields ...string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(strings.Join(fields, "\x00")))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
