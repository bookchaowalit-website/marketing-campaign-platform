package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/testdb"
	"github.com/google/uuid"
	sendgridmail "github.com/sendgrid/sendgrid-go/helpers/mail"
)

// outbox stands in for the mail provider and keeps what it was given.
type outbox struct {
	StubEmailService
	mails  []domain.CampaignMail
	before func(domain.CampaignMail) error // runs before a mail is taken
}

func (o *outbox) SendCampaignMail(m domain.CampaignMail) error {
	if o.before != nil {
		if err := o.before(m); err != nil {
			return err
		}
	}
	o.mails = append(o.mails, m)
	return nil
}

func (o *outbox) addresses() string {
	var all []string
	for _, m := range o.mails {
		all = append(all, m.To)
	}
	return strings.Join(all, " ")
}

// mailing is one organization with a list and a campaign on a real database.
type mailing struct {
	*testing.T
	db                        *sql.DB
	out                       *outbox
	links                     *UnsubscribeLinks
	campaigns                 *EmailCampaignService
	people                    *EmailMarketingService
	org, list, user, campaign string
}

const publicAddress = "https://app.example.test"

func newMailing(t *testing.T) *mailing {
	t.Helper()
	t.Setenv("FRONTEND_URL", publicAddress)
	db := testdb.Open(t)
	links, err := NewUnsubscribeLinks("", uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	m := &mailing{T: t, db: db, out: &outbox{}, links: links, people: NewEmailMarketingService(db), org: uuid.NewString(), user: uuid.NewString()}
	m.campaigns = NewEmailCampaignService(db, m.out, links)
	m.exec(`INSERT INTO organizations (id, name, slug) VALUES ($1::uuid, 'Test', $1::text)`, m.org)
	m.exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1::uuid, $1::text || '@example.test', $1::text, 'Tester')`, m.user)
	m.exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, m.org, m.user)
	list, err := m.people.CreateList(context.Background(), m.org, "News", "")
	if err != nil {
		t.Fatal(err)
	}
	m.list = list.ID
	m.campaign = m.newCampaign(`<body><a href="https://shop.example/?a=1&amp;b=2#top">Shop</a></body>`)
	return m
}

func (m *mailing) exec(query string, args ...any) {
	m.Helper()
	if _, err := m.db.Exec(query, args...); err != nil {
		m.Fatalf("%v\n%s", err, query)
	}
}

func (m *mailing) text(query string, args ...any) string {
	m.Helper()
	var value sql.NullString
	if err := m.db.QueryRow(query, args...).Scan(&value); err != nil {
		m.Fatalf("%v\n%s", err, query)
	}
	return value.String
}

func TestEveryCampaignMailCanBeUnsubscribed(t *testing.T) {
	m := newMailing(t)
	person := m.add("one@example.test")
	m.send()
	if len(m.out.mails) != 1 {
		t.Fatalf("sent %d mails, want 1", len(m.out.mails))
	}
	got := m.out.mails[0]
	prefix := publicAddress + "/api/go/v1/email/unsubscribe?token="
	if !strings.HasPrefix(got.UnsubscribeURL, prefix) {
		t.Fatalf("link: %s", got.UnsubscribeURL)
	}
	if !strings.Contains(got.HTML, `<a href="`+got.UnsubscribeURL+`"`) || !strings.Contains(got.Text, got.UnsubscribeURL) {
		t.Errorf("the link is not visible in both versions:\n%s\n%s", got.HTML, got.Text)
	}
	target, err := m.links.Read(strings.TrimPrefix(got.UnsubscribeURL, prefix))
	if err != nil || target.OrganizationID != m.org || target.SubscriberID != person {
		t.Errorf("the link stands for %+v (%v)", target, err)
	}
	if send := m.text(`SELECT id FROM email_sends`); target.SendID != send {
		t.Errorf("send: got %s, want %s", target.SendID, send)
	}
}

func TestAMailWithoutAWorkingLinkIsNotSent(t *testing.T) {
	m := newMailing(t)
	m.add("one@example.test")
	for name, address := range map[string]string{"no address": "", "plain http": "http://app.example.test", "not an address": "app"} {
		t.Setenv("FRONTEND_URL", address)
		if err := m.trySend(); !errors.Is(err, domain.ErrNoUnsubscribeLink) {
			t.Errorf("%s: %v", name, err)
		}
	}
	t.Setenv("FRONTEND_URL", publicAddress)
	if err := NewEmailCampaignService(m.db, m.out, nil).SendEmailCampaign(context.Background(), m.org, m.campaign); !errors.Is(err, domain.ErrNoUnsubscribeLink) {
		t.Errorf("no signing key: %v", err)
	}
	// The link would sit inside a comment, a style block or a hidden part.
	for _, content := range []string{"<p>Hi</p><!-- draft", "<p>Hi</p><p title='half a tag", "<p>Hi</p><style>p{}", `<div style="display: none">Preview`, `<template>`, `<textarea>`} {
		campaign := m.newCampaign(content)
		m.approve(campaign)
		if err := m.campaigns.SendEmailCampaign(context.Background(), m.org, campaign); err == nil {
			t.Errorf("%q was sent", content)
		}
		if status := m.text(`SELECT status FROM email_sends WHERE campaign_id = $1`, campaign); status == "sent" {
			t.Errorf("%q is recorded as sent", content)
		}
	}
	if len(m.out.mails) != 0 {
		t.Errorf("%d mails left without a link", len(m.out.mails))
	}
}

func TestUnsubscribedPeopleAreNeverSentToAgain(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	gone, stays, spam := m.add("gone@example.test"), m.add("stays@example.test"), m.add("spam@example.test")
	m.send()
	for _, sent := range m.out.mails {
		if sent.To == "gone@example.test" {
			for range 2 { // a repeat is harmless
				if err := m.campaigns.Unsubscribe(ctx, strings.SplitN(sent.UnsubscribeURL, "=", 2)[1]); err != nil {
					t.Fatal(err)
				}
			}
		}
		if sent.To == "spam@example.test" {
			target, _ := m.links.Read(strings.SplitN(sent.UnsubscribeURL, "=", 2)[1])
			if err := m.campaigns.TrackEmailEvent(ctx, target.SendID, "complained", nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := m.text(`SELECT unsubscribed_count FROM email_campaigns WHERE id = $1`, m.campaign); n != "1" {
		t.Errorf("unsubscribed_count is %s, want 1", n)
	}
	for _, id := range []string{gone, spam} {
		if status := m.text(`SELECT status FROM email_subscribers WHERE id = $1`, id); status == "active" {
			t.Errorf("%s is still active", id)
		}
	}

	// Imported again, in other letter case, and once more after the row was removed.
	m.add(" GONE@Example.test")
	m.exec(`DELETE FROM email_subscribers WHERE id = $1`, spam)
	m.add("Spam@example.test")
	// Set back by hand: the separate list still holds.
	m.exec(`UPDATE email_subscribers SET status = 'active' WHERE id = $1`, gone)

	m.out.mails = nil
	m.campaign = m.newCampaign("<p>Second</p>")
	m.send()
	if got := m.out.addresses(); got != "stays@example.test" {
		t.Errorf("sent to %q, want only the person who stayed (%s)", got, stays)
	}
}

func TestUnsubscribingWhileACampaignIsBeingSent(t *testing.T) {
	m := newMailing(t)
	m.add("a@example.test")
	late := m.add("b@example.test")
	m.out.before = func(domain.CampaignMail) error {
		_, err := m.db.Exec(`UPDATE email_subscribers SET status = 'unsubscribed' WHERE id = $1`, late)
		return err
	}
	m.send()
	if got := m.out.addresses(); got != "a@example.test" {
		t.Errorf("sent to %q", got)
	}
}

func TestUnsubscribeLinksCannotBeForged(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	target := UnsubscribeTarget{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	before, err := NewUnsubscribeLinks("", first)
	if err != nil {
		t.Fatal(err)
	}
	good, err := before.Sign(target)
	if err != nil {
		t.Fatal(err)
	}
	// A dedicated key that is added later keeps old links alive.
	after, _ := NewUnsubscribeLinks(second, first)
	if got, err := after.Read(good); err != nil || got != target {
		t.Errorf("%+v %v", got, err)
	}
	other, _ := NewUnsubscribeLinks("", second)
	raw, _ := base64.RawURLEncoding.DecodeString(good)
	changed := func(at int) string {
		copied := append([]byte(nil), raw...)
		copied[at] ^= 1
		return base64.RawURLEncoding.EncodeToString(copied)
	}
	for name, signed := range map[string]string{
		"empty": "", "text": "hello", "short": good[:20], "longer": good + "AA",
		"other organization": changed(0), "other subscriber": changed(16), "other mail": changed(32), "other signature": changed(len(raw) - 1),
	} {
		if _, err := before.Read(signed); !errors.Is(err, ErrInvalidUnsubscribeLink) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := other.Read(good); !errors.Is(err, ErrInvalidUnsubscribeLink) {
		t.Errorf("another key: %v", err)
	}
	if _, err := NewUnsubscribeLinks("short", first); err == nil {
		t.Error("a short key was accepted")
	}
}

func TestProvidersSendTheOneClickHeaders(t *testing.T) {
	link := publicAddress + "/api/go/v1/email/unsubscribe?token=abc"
	m := domain.CampaignMail{To: "one@example.test", Name: "Ünal\r\nBcc: x@example.test", Subject: "Neuigkeiten für\r\nDich", HTML: "<p>สวัสดี</p>", Text: "สวัสดี", UnsubscribeURL: link}

	raw, err := rawCampaignMail("Shop", "news@example.test", m)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	for name, check := range map[string][2]string{
		"List-Unsubscribe":      {parsed.Header.Get("List-Unsubscribe"), "<" + link + ">"},
		"List-Unsubscribe-Post": {parsed.Header.Get("List-Unsubscribe-Post"), "List-Unsubscribe=One-Click"},
		"Subject":               {subject, "Neuigkeiten für Dich"},
		"Bcc":                   {parsed.Header.Get("Bcc"), ""},
	} {
		if check[0] != check[1] {
			t.Errorf("%s: got %q, want %q", name, check[0], check[1])
		}
	}
	_, params, _ := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	parts := multipart.NewReader(parsed.Body, params["boundary"])
	for _, want := range []string{m.Text, m.HTML} {
		part, err := parts.NextRawPart()
		if err != nil {
			t.Fatal(err)
		}
		if body, _ := io.ReadAll(quotedprintable.NewReader(part)); string(body) != want {
			t.Errorf("body: got %q, want %q", body, want)
		}
	}

	message, err := (&SendGridEmailService{fromEmail: "news@example.test"}).campaignMessage(m)
	if err != nil {
		t.Fatal(err)
	}
	body := string(sendgridmail.GetRequestBody(message))
	for _, want := range []string{`"List-Unsubscribe":`, link, `"List-Unsubscribe-Post":"List-Unsubscribe=One-Click"`} {
		if !strings.Contains(body, want) {
			t.Errorf("SendGrid: missing %s in %s", want, body)
		}
	}

	m.UnsubscribeURL = ""
	if _, err := rawCampaignMail("Shop", "news@example.test", m); !errors.Is(err, domain.ErrNoUnsubscribeLink) {
		t.Errorf("SES without a link: %v", err)
	}
	if err := (&SendGridEmailService{}).SendCampaignMail(m); !errors.Is(err, domain.ErrNoUnsubscribeLink) {
		t.Errorf("SendGrid without a link: %v", err)
	}
	if err := (&StubEmailService{}).SendCampaignMail(m); !errors.Is(err, domain.ErrNoUnsubscribeLink) {
		t.Errorf("stub without a link: %v", err)
	}
}
