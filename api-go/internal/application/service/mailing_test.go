package service

import (
	"context"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// The steps between an address and a mail that went out, for the tests of this package.

// add puts a person who agreed to get mail on the list and returns the subscriber's ID.
func (m *mailing) add(address string) string {
	m.Helper()
	person, err := m.people.AddSubscriber(context.Background(), m.org, address, "", "", "import", []string{m.list}, m.consent())
	if err != nil {
		m.Fatal(err)
	}
	return person.ID
}

func (m *mailing) consent() *domain.EmailConsent {
	return &domain.EmailConsent{Source: "signup form", WordingVersion: "2026-01", ObtainedAt: time.Now().Add(-time.Hour), RecordedBy: m.user}
}

func (m *mailing) newCampaign(content string) string {
	m.Helper()
	campaign, err := m.people.CreateCampaign(context.Background(), m.org, "Launch", "Hello", "", "", content, []string{m.list})
	if err != nil {
		m.Fatal(err)
	}
	return campaign.ID
}

func (m *mailing) trySend() error {
	return m.campaigns.SendEmailCampaign(context.Background(), m.org, m.campaign)
}

func (m *mailing) send() {
	m.Helper()
	if err := m.trySend(); err != nil {
		m.Fatal(err)
	}
}
