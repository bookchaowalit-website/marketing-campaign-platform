package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

func TestOnlyPeopleWithRecordedConsentGetMail(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	imported, err := m.people.AddSubscriber(ctx, m.org, "imported@example.test", "", "", "import", []string{m.list}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if imported.ConsentState != "unknown" {
		t.Errorf("an import without evidence counts as %q", imported.ConsentState)
	}
	if err := m.trySend(); !errors.Is(err, ErrNoRecipients) || len(m.out.mails) != 0 {
		t.Fatalf("without consent: %v, %d mails", err, len(m.out.mails))
	}
	if status := m.text(`SELECT status FROM email_campaigns WHERE id = $1`, m.campaign); status == "sending" || status == "sent" {
		t.Errorf("the campaign is %s", status)
	}

	m.add("agreed@example.test")
	m.send()
	if got := m.out.addresses(); got != "agreed@example.test" {
		t.Errorf("sent to %q", got)
	}
	lists, err := m.people.GetLists(ctx, m.org)
	if err != nil || lists[0].SubscriberCount != 2 || lists[0].MailableCount != 1 {
		t.Errorf("list numbers: %+v %v", lists[0], err)
	}

	// Recorded later, with the evidence kept.
	consent := m.consent()
	if _, err := m.people.RecordConsent(ctx, m.org, imported.ID, consent); err != nil {
		t.Fatal(err)
	}
	if got := m.text(`SELECT concat_ws('|', state, source, wording_version, recorded_by) FROM email_consent_events WHERE subscriber_id = $1`, imported.ID); got != "granted|signup form|2026-01|"+m.user {
		t.Errorf("evidence: %s", got)
	}
	m.out.mails = nil
	m.campaign = m.newCampaign("<p>Second</p>")
	m.send()
	if got := m.out.addresses(); got != "agreed@example.test imported@example.test" {
		t.Errorf("sent to %q", got)
	}

	// Unsubscribing withdraws the consent, and neither the API nor an import undoes it.
	for _, sent := range m.out.mails {
		if sent.To == "imported@example.test" {
			if err := m.campaigns.Unsubscribe(ctx, strings.SplitN(sent.UnsubscribeURL, "=", 2)[1]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := m.text(`SELECT string_agg(state || ' ' || source, ', ' ORDER BY created_at) FROM email_consent_events WHERE subscriber_id = $1`, imported.ID); got != "granted signup form, withdrawn unsubscribed" {
		t.Errorf("history: %s", got)
	}
	if _, err := m.people.RecordConsent(ctx, m.org, imported.ID, consent); !errors.Is(err, ErrConsentWithdrawn) {
		t.Errorf("consent after leaving: %v", err)
	}
	m.add("IMPORTED@example.test")
	if got := m.text(`SELECT consent_state FROM email_subscribers WHERE id = $1`, imported.ID); got != "withdrawn" {
		t.Errorf("after a new import the consent is %s", got)
	}
}

func TestConsentNeedsCompleteEvidence(t *testing.T) {
	m := newMailing(t)
	for name, consent := range map[string]domain.EmailConsent{
		"no source":  {WordingVersion: "v1", ObtainedAt: time.Now()},
		"no wording": {Source: "form", WordingVersion: "  ", ObtainedAt: time.Now()},
		"no time":    {Source: "form", WordingVersion: "v1"},
		"future":     {Source: "form", WordingVersion: "v1", ObtainedAt: time.Now().Add(time.Hour)},
		"too long":   {Source: strings.Repeat("x", 101), WordingVersion: "v1", ObtainedAt: time.Now()},
	} {
		if _, err := m.people.AddSubscriber(context.Background(), m.org, "a@example.test", "", "", "", nil, &consent); !errors.Is(err, ErrInvalidConsent) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := m.text(`SELECT COUNT(*) FROM email_subscribers`); n != "0" {
		t.Errorf("%s people were added with incomplete evidence", n)
	}
	// Also a program that writes to the table directly cannot leave it out.
	if _, err := m.db.Exec(`INSERT INTO email_subscribers (organization_id, email, consent_state) VALUES ($1, 'b@example.test', 'granted')`, m.org); err == nil {
		t.Error("the database took consent without evidence")
	}
}
