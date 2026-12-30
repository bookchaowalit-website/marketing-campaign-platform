package service

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go/aws/awserr"
)

func TestOnlyACertainFailureMayBeTriedAgain(t *testing.T) {
	// The server takes the request and hangs up without an answer.
	drops := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { panic(http.ErrAbortHandler) }))
	defer drops.Close()
	_, dropped := http.Post(drops.URL, "text/plain", nil)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + listener.Addr().String()
	listener.Close()
	_, neverConnected := http.Post(closed, "text/plain", nil)

	for name, c := range map[string]struct {
		err   error
		again bool
	}{
		"connection dropped":  {dropped, false},
		"never connected":     {neverConnected, true},
		"refused":             {notSent(errors.New("status 400")), true},
		"SES answered 400":    {sesError(awserr.NewRequestFailure(awserr.New("MessageRejected", "no", nil), 400, "r")), true},
		"SES answered 503":    {sesError(awserr.NewRequestFailure(awserr.New("ServiceUnavailable", "no", nil), 503, "r")), false},
		"SES never connected": {sesError(awserr.New("RequestError", "send", neverConnected)), true},
		"SES connection drop": {sesError(awserr.New("RequestError", "send", io.ErrUnexpectedEOF)), false},
		"anything not known":  {errors.New("something"), false},
	} {
		if c.err == nil || certainlyNotSent(c.err) != c.again {
			t.Errorf("%s: %v, may be tried again: %v", name, c.err, !c.again)
		}
	}
}
