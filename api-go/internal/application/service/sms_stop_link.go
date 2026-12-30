package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// An SMS is paid by length, so its link holds a short random code and not the
// long signed text of the mails.

// checkStopLink tells whether the link can be made, before a campaign starts.
func checkStopLink() error {
	if err := domain.CheckPublicURL(publicBase()); err != nil {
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
