package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// An SMS is paid by length, so its link holds a short random code and not the
// long signed text of the mails.

// longestSMS leaves room for the link: Twilio refuses more than 1600 characters.
const longestSMS = 1400

func checkSMSLength(message string) error {
	if utf8.RuneCountInString(message) > longestSMS {
		return fmt.Errorf("%w: the message may have %d characters at most", domain.ErrInvalidCampaign, longestSMS)
	}
	return nil
}

// checkStopLink tells whether the link can be made, before a campaign starts. A
// real message needs a link that opens on the phone of its reader.
func checkStopLink(real bool) error {
	if real && !strings.HasPrefix(publicBase(), "https://") {
		return errors.New("the link to stop messages cannot be made: FRONTEND_URL must start with https://")
	}
	if err := checkPublicBase(); err != nil {
		return fmt.Errorf("the link to stop messages cannot be made: FRONTEND_URL: %w", err)
	}
	return nil
}

// withStopLink adds the link of one person to a message.
func (s *SMSService) withStopLink(orgID, subscriberID, message string) (string, error) {
	code, err := s.subscriberRepo.OptOutCode(orgID, subscriberID, rand.Text()[:16])
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(message) + "\nStop: " + publicBase() + "/stop/" + code, nil
}

// OptedOut tells whether the person of a link already left.
func (s *SMSService) OptedOut(ctx context.Context, code string) (bool, error) {
	out, err := s.subscriberRepo.OptedOutByCode(ctx, code)
	if errors.Is(err, domain.ErrNotFound) {
		return false, ErrInvalidUnsubscribeLink
	}
	return out, err
}

// OptOutByLink stops the messages to the person of a link.
func (s *SMSService) OptOutByLink(ctx context.Context, code string) error {
	if _, err := s.OptedOut(ctx, code); err != nil {
		return err
	}
	return s.subscriberRepo.OptOutByCode(ctx, code)
}
