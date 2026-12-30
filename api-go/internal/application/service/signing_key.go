package service

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// CheckSigningKey refuses a JWT_SECRET that is missing, short or one of the
// example values of this repository. Anyone who knows the key can sign in as
// any user.
func CheckSigningKey(key string) error {
	if utf8.RuneCountInString(key) < 32 || strings.HasPrefix(key, "your-") {
		return errors.New("JWT_SECRET must be a random value of at least 32 characters (openssl rand -hex 32), the same in api-go and api-python")
	}
	return nil
}
