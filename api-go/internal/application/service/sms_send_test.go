package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/repository"
)

// smsTo sends the campaign of newMailing through a provider that answers with status.
func smsTo(t *testing.T, status int) (*mailing, string) {
	t.Helper()
	m, campaign, _ := smsText(t, status)
	return m, campaign
}

// smsText also returns the last message that the provider was given.
func smsText(t *testing.T, status int) (*mailing, string, string) {
	t.Helper()
	var text string
	ctx := context.Background()
	m := newMailing(t)
	m.kinds()
	campaign := m.text(`SELECT id FROM sms_campaigns`)
	m.exec(`INSERT INTO sms_subscribers (org_id, list_id, phone) SELECT org_id, id, '+66000000000' FROM sms_lists`)
	m.exec(`UPDATE sms_campaigns SET status = 'approved', approved_by = $1, approved_at = NOW()`, m.user)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text = r.FormValue("Body")
		http.Error(w, `{"code": 21211, "message": "not a phone number"}`, status)
	}))
	defer provider.Close()
	sms := NewSMSService(repository.NewSMSListRepository(m.db), repository.NewSMSSubscriberRepository(m.db),
		repository.NewSMSCampaignRepository(m.db), repository.NewSMSLogRepository(m.db),
		&TwilioClient{BaseURL: provider.URL, httpClient: provider.Client()})

	if err := sms.SendCampaign(ctx, m.org, campaign); err != nil {
		t.Fatal(err)
	}
	return m, campaign, text
}

func TestEveryMessageHasItsStopLink(t *testing.T) {
	ctx := context.Background()
	m, _, text := smsText(t, http.StatusGatewayTimeout)
	code := m.text(`SELECT opt_out_code FROM sms_subscribers`)
	if len(code) != 16 || !strings.HasSuffix(text, "\nStop: "+publicBase()+"/stop/"+code) {
		t.Fatalf("code %q, message %q", code, text)
	}
	m.exec(`UPDATE sms_lists SET subscriber_count = 1`)
	people := repository.NewSMSSubscriberRepository(m.db)
	sms := NewSMSService(nil, people, nil, nil, nil)
	if out, err := sms.OptedOut(ctx, code); out || err != nil {
		t.Errorf("looking: %v, %v", out, err)
	}
	for range 2 {
		if err := sms.OptOutByLink(ctx, code); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := sms.OptedOut(ctx, code); !out || err != nil {
		t.Errorf("afterwards: %v, %v", out, err)
	}
	if got := m.text(`SELECT (SELECT subscriber_count FROM sms_lists) || ' ' || (SELECT opt_out_count FROM sms_campaigns)`); got != "0 1" {
		t.Errorf("list and campaign count %q", got)
	}
	if _, err := people.OptOutCode(m.org, m.text(`SELECT id FROM sms_subscribers`), "other"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a message to a person who left: %v", err)
	}
	if err := sms.OptOutByLink(ctx, "made-up"); !errors.Is(err, ErrInvalidUnsubscribeLink) {
		t.Errorf("a made-up link: %v", err)
	}
}

func TestAMessageThatMayHaveLeftIsNotSentAgain(t *testing.T) {
	m, campaign := smsTo(t, http.StatusGatewayTimeout)
	if got := m.text(`SELECT status || ' ' || (error_message <> '') FROM sms_logs`); got != "pending true" {
		t.Errorf("the message says %q", got)
	}
	if got := m.state("sms_campaigns", campaign); got != "sent" {
		t.Errorf("the campaign is %s, so it could be sent again", got)
	}
	if got := m.text(`SELECT sent_count || ' ' || failed_count FROM sms_campaigns`); got != "0 0" {
		t.Errorf("sent and failed: %s", got)
	}
	if c, err := repository.NewSMSCampaignRepository(m.db).GetByID(m.org, campaign); err != nil || c.UnknownCount != 1 {
		t.Errorf("unknown: %+v, %v", c, err)
	}
	if got := m.text(`SELECT COALESCE(string_agg(DISTINCT title, ','), '') FROM notifications WHERE type = 'sent'`); got != "SMS campaign ended, but it is not known whether any message went out" {
		t.Errorf("the notice says %q", got)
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

func TestAMessageLeavesRoomForItsStopLink(t *testing.T) {
	sms := NewSMSService(nil, nil, nil, nil, nil)
	long := &domain.SMSCampaign{MessageTemplate: strings.Repeat("ก", longestSMS+1)}
	if err := sms.CreateCampaign(context.Background(), long); !errors.Is(err, domain.ErrInvalidCampaign) {
		t.Errorf("create: %v", err)
	}
	if _, err := sms.UpdateCampaign(context.Background(), long); !errors.Is(err, domain.ErrInvalidCampaign) {
		t.Errorf("update: %v", err)
	}
	t.Setenv("FRONTEND_URL", "https://app.example?source=sms")
	if checkStopLink(false) == nil {
		t.Error("an address with a query was accepted")
	}
	t.Setenv("FRONTEND_URL", "http://127.0.0.1:3000")
	if checkStopLink(false) != nil || checkStopLink(true) == nil {
		t.Error("the developer's own machine is for messages that stay there")
	}
}

func TestOnePhoneIsWrittenOneWay(t *testing.T) {
	for written, want := range map[string]string{
		"+66 81-234 5678": "+66812345678", "+1 (415) 555-0100": "+14155550100",
		"4155550100": "", "0812345678": "", "+0812345678": "", "+66": "", "+66abc12345": "",
	} {
		if got, ok := domain.PhoneNumber(written); ok != (want != "") || ok && got != want {
			t.Errorf("%q became %q, %v", written, got, ok)
		}
	}
}
