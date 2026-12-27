package service

import (
	"strings"
	"testing"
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
