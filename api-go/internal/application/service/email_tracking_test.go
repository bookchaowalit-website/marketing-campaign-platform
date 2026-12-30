package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestTrackedMail(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://app.example/")
	s := &EmailCampaignService{}
	mail := `<body><a href="https://shop.example/?a=1&amp;b=2">x</a><a href="mailto:me@example.test">m</a></BODY>`
	got := s.tracked(mail, "S1", true)
	for _, want := range []string{
		`href="https://app.example/api/go/v1/email/track/click?send_id=S1&amp;url=https%3A%2F%2Fshop.example%2F%3Fa%3D1%26b%3D2"`,
		`href="mailto:me@example.test"`,
		`<img src="https://app.example/api/go/v1/email/track/open?send_id=S1" width="1" height="1" alt=""></BODY>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if s.tracked(mail, "S1", false) != mail {
		t.Error("tracking that is off must leave the mail alone")
	}
}

// The mail wraps a link whatever the case of its scheme, so the click must accept it.
func TestAClickOnAnUpperCaseLinkIsAccepted(t *testing.T) {
	m := newMailing(t)
	person := m.add("one@example.test")
	campaign := m.newCampaign(`<a href="HTTPS://shop.example/Sale">Sale</a><a href="https://shop.example/o'reilly">Book</a>`)
	send := uuid.NewString()
	m.exec(`INSERT INTO email_sends (id, campaign_id, subscriber_id, status) VALUES ($1, $2, $3, 'sent')`, send, campaign, person)
	for link, want := range map[string]bool{
		"HTTPS://shop.example/Sale": true, "HTTPS://shop.example/Other": false,
		"https://shop.example/o'reilly": true, "https://shop.example/o": false,
	} {
		if got, err := m.campaigns.LinkInCampaign(context.Background(), send, link); err != nil || got != want {
			t.Errorf("%s: %v %v", link, got, err)
		}
	}
}
