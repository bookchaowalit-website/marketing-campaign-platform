package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/repository"
)

// smsTo sends the campaign of newMailing through a provider that answers with status.
func smsTo(t *testing.T, status int) (*mailing, string) {
	t.Helper()
	ctx := context.Background()
	m := newMailing(t)
	m.kinds()
	campaign := m.text(`SELECT id FROM sms_campaigns`)
	m.exec(`INSERT INTO sms_subscribers (org_id, list_id, phone) SELECT org_id, id, '+66000000000' FROM sms_lists`)
	m.exec(`UPDATE sms_campaigns SET status = 'approved', approved_by = $1, approved_at = NOW()`, m.user)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"code": 21211, "message": "not a phone number"}`, status)
	}))
	defer provider.Close()
	sms := NewSMSService(repository.NewSMSListRepository(m.db), repository.NewSMSSubscriberRepository(m.db),
		repository.NewSMSCampaignRepository(m.db), repository.NewSMSLogRepository(m.db),
		&TwilioClient{BaseURL: provider.URL, httpClient: provider.Client()})

	if err := sms.SendCampaign(ctx, m.org, campaign); err != nil {
		t.Fatal(err)
	}
	return m, campaign
}

func TestAMessageThatMayHaveLeftIsNotSentAgain(t *testing.T) {
	m, campaign := smsTo(t, http.StatusGatewayTimeout)
	if got := m.text(`SELECT status || ' ' || (error_message <> '') FROM sms_logs`); got != "pending true" {
		t.Errorf("the message says %q", got)
	}
	if got := m.state("sms_campaigns", campaign); got != "sent" {
		t.Errorf("the campaign is %s, so it could be sent again", got)
	}
}

func TestARefusedMessageIsStoredAsFailed(t *testing.T) {
	ctx := context.Background()
	m, campaign := smsTo(t, http.StatusBadRequest)
	if got := m.state("sms_campaigns", campaign); got != "failed" {
		t.Errorf("the campaign is %s", got)
	}
	if got := m.text(`SELECT status || ' ' || (error_message <> '') FROM sms_logs`); got != "failed true" {
		t.Errorf("the message says %q", got)
	}
	m.exec(`UPDATE sms_campaigns SET status = 'sending'`)
	if err := RecoverAfterRestart(ctx, m.db); err != nil {
		t.Fatal(err)
	}
	if got := m.state("sms_campaigns", campaign); got != "failed" {
		t.Errorf("after a restart the campaign is %s", got)
	}
}
