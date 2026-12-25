package service

import (
	"errors"
	"net/url"
)

// withoutURL drops the address from a failed request. Some platforms take the
// app secret or the access token in the query string, net/http puts the whole
// address in its error, and these errors reach the caller and the sync log.
func withoutURL(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}
