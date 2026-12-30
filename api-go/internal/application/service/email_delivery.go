package service

import (
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/aws/aws-sdk-go/aws/awserr"
)

// errNotSent marks a mail that certainly did not leave: the provider refused it
// or it failed before anything was sent. Only such a mail is tried again.
var errNotSent = errors.New("the mail was not sent")

func notSent(err error) error { return fmt.Errorf("%w: %w", errNotSent, err) }

// refusal is true for an answer that says no to the message. A 5xx or a timeout
// may come from a gateway behind which the message was taken.
func refusal(status int) bool {
	return status >= 400 && status < 500 && status != http.StatusRequestTimeout
}

// certainlyNotSent is false whenever the provider may have taken the message.
func certainlyNotSent(err error) bool {
	var op *net.OpError
	return errors.Is(err, errNotSent) || (errors.As(err, &op) && op.Op == "dial") // a connection that was never made
}

// sesError marks the SES failures that leave no doubt.
func sesError(err error) error {
	var answer awserr.RequestFailure
	if errors.As(err, &answer) && refusal(answer.StatusCode()) {
		return notSent(err)
	}
	var failure awserr.Error
	if !errors.As(err, &failure) {
		return err
	}
	switch failure.Code() {
	case "NoCredentialProviders", "InvalidParameter": // found before a request is made
		return notSent(err)
	}
	if failure.OrigErr() != nil && certainlyNotSent(failure.OrigErr()) {
		return notSent(err)
	}
	return err
}
