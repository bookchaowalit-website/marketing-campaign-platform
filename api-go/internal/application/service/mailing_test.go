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
	campaign, err := m.people.CreateCampaign(context.Background(), m.org, EmailCampaignInput{Name: "Launch", Subject: "Hello", HTMLContent: content, ListIDs: []string{m.list}})
	if err != nil {
		m.Fatal(err)
	}
	return campaign.ID
}

// approve puts the approval on a campaign without the steps before it.
func (m *mailing) approve(id string) {
	m.Helper()
	m.exec(`UPDATE email_campaigns SET status = 'approved', approved_by = $2, approved_at = NOW() WHERE id = $1`, id, m.user)
}

// trySend approves the campaign unless it went out already, and sends it.
func (m *mailing) trySend() error {
	m.Helper()
	if m.text(`SELECT status FROM email_campaigns WHERE id = $1`, m.campaign) != "sent" {
		m.approve(m.campaign)
	}
	return m.campaigns.SendEmailCampaign(context.Background(), m.org, m.campaign)
}

func (m *mailing) send() {
	m.Helper()
	if err := m.trySend(); err != nil {
		m.Fatal(err)
	}
}
