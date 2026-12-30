package service

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

func TestARestartWhileSendingLeavesNothingStuck(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.kinds()
	got, maybe := m.add("got@example.test"), m.add("maybe@example.test")
	m.add("later@example.test")
	m.approve(m.campaign)
	m.exec(`UPDATE email_campaigns SET status = 'sending' WHERE id = $1`, m.campaign)
	m.exec(`INSERT INTO email_sends (campaign_id, subscriber_id, status, sent_at) VALUES ($1, $2, 'sent', NOW())`, m.campaign, got)
	m.exec(`INSERT INTO email_sends (campaign_id, subscriber_id, status) VALUES ($1, $2, 'pending')`, m.campaign, maybe)
	m.exec(`UPDATE sms_campaigns SET status = 'approved', approved_by = $1, approved_at = NOW()`, m.user)
	m.exec(`UPDATE sms_campaigns SET status = 'sending'`)
	m.exec(`INSERT INTO sms_logs (campaign_id, phone, status) SELECT id, '+66000000000', 'pending' FROM sms_campaigns`)

	if err := RecoverAfterRestart(ctx, m.db); err != nil {
		t.Fatal(err)
	}
	if got := m.state("email_campaigns", m.campaign); got != "failed" {
		t.Fatalf("the mail campaign is %s", got)
	}
	if got := m.text(`SELECT status FROM sms_campaigns`); got != "sent" {
		t.Errorf("the SMS campaign, of which one may have gone out, is %s", got)
	}
	m.send()
	if got := m.out.addresses(); got != "later@example.test" {
		t.Errorf("after the restart mail went to %q", got)
	}
	if got := m.text(`SELECT status || ' ' || sent_count FROM email_campaigns WHERE id = $1`, m.campaign); got != "sent 2" {
		t.Errorf("the campaign says %q, want both mails counted", got)
	}
}

func TestPlannedPostsSurviveARestart(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.kinds()
	before := NewSocialPublishService(m.db, "", "")
	plan := func(at time.Time) string {
		post, err := before.CreatePost(ctx, m.org, m.text(`SELECT id FROM social_publish_accounts`), "Soon", nil, &at)
		if err != nil {
			t.Fatal(err)
		}
		m.exec(`UPDATE social_publish_posts SET status = 'approved', approved_by = $2, approved_at = NOW() WHERE id = $1`, post.ID, m.user)
		return post.ID
	}
	soon, old, far := plan(time.Now().Add(200*time.Millisecond)), plan(time.Now().Add(-24*time.Hour)), plan(time.Now().Add(time.Hour))

	if err := NewSocialPublishService(m.db, "", "").ResumeTimers(ctx); err != nil {
		t.Fatal(err)
	}
	if got := m.text(`SELECT error_msg FROM social_publish_posts WHERE id = $1 AND status = 'failed'`, old); got != "The server was not running at the planned time." {
		t.Errorf("a post from yesterday: %q", got)
	}
	// No LinkedIn app is set up here, so it fails, which shows that the timer tried.
	for range 50 {
		if m.state("social_publish_posts", soon) == "failed" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := m.state("social_publish_posts", soon); got != "failed" {
		t.Errorf("the planned post was not taken at its time: %s", got)
	}
	if got := m.state("social_publish_posts", far); got != "approved" {
		t.Errorf("a post for later is %s", got)
	}
}

// Migration 020 may run again, so it can be tried on data as the versions before it left them.
func TestAnOldSpamComplaintStopsMail(t *testing.T) {
	m := newMailing(t)
	angry := m.add("angry@example.test")
	m.add("fine@example.test")
	m.exec(`INSERT INTO email_sends (campaign_id, subscriber_id, status, sent_at, complained_at) VALUES ($1, $2, $3, NOW(), NOW())`,
		m.newCampaign("<p>Old</p>"), angry, "complained")
	migration, err := os.ReadFile("../../../migrations/020_email_unsubscribe.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	m.exec(string(migration))
	m.send()
	if got := m.out.addresses(); got != "fine@example.test" {
		t.Errorf("sent to %q", got)
	}
}

// Rows from before approvals were never approved, and the database refuses to
// call them sent. The start of the server must not fail on them.
func TestARestartSettlesCampaignsFromBeforeApprovals(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.kinds()
	// Old rows: the database lets nothing become "sending" without an approval now.
	for _, table := range []string{"email_campaigns", "sms_campaigns", "social_publish_posts"} {
		m.exec(`ALTER TABLE ` + table + ` DISABLE TRIGGER guard_approval`)
		status := "sending"
		if table == "social_publish_posts" {
			status = "publishing"
		}
		m.exec(`UPDATE ` + table + ` SET status = '` + status + `'`)
		m.exec(`ALTER TABLE ` + table + ` ENABLE TRIGGER guard_approval`)
	}
	m.exec(`INSERT INTO sms_logs (campaign_id, phone, status) SELECT id, '+66000000000', 'sent' FROM sms_campaigns`)
	m.exec(`INSERT INTO sms_logs (campaign_id, phone, status) SELECT id, '+66000000001', 'failed' FROM sms_campaigns`)

	if err := RecoverAfterRestart(ctx, m.db); err != nil {
		t.Fatal(err)
	}
	if got := m.text(`SELECT status || ' ' || sent_count || ' ' || failed_count FROM sms_campaigns`); got != "cancelled 1 1" {
		t.Errorf("the SMS campaign, of which one went out, says %q", got)
	}
	if got := m.state("email_campaigns", m.campaign); got != "failed" {
		t.Errorf("the mail campaign is %s", got)
	}
	if got := m.text(`SELECT status FROM social_publish_posts`); got != "failed" {
		t.Errorf("the post is %s", got)
	}
}

func TestARetryInWhichEveryMailFailsCanBeTriedAgain(t *testing.T) {
	m := newMailing(t)
	got := m.add("got@example.test")
	m.add("later@example.test")
	m.exec(`INSERT INTO email_sends (campaign_id, subscriber_id, status, sent_at) VALUES ($1, $2, 'sent', NOW())`, m.campaign, got)
	const state = `SELECT status || ' ' || sent_count FROM email_campaigns WHERE id = $1`

	m.out.before = func(domain.CampaignMail) error { return notSent(errors.New("the provider refused")) }
	if err := m.trySend(); err == nil {
		t.Error("a try in which nothing went out reported success")
	}
	if got := m.text(state, m.campaign); got != "failed 1" {
		t.Errorf("after the failed try: %q", got)
	}
	m.out.before = nil
	m.send()
	if got := m.text(state, m.campaign); got != "sent 2" {
		t.Errorf("after the good try: %q", got)
	}
	// Nothing is left to send, and nothing fails: the campaign is sent.
	m.exec(`UPDATE email_campaigns SET status = 'failed' WHERE id = $1`, m.campaign)
	m.send()
	if got := m.text(state, m.campaign); got != "sent 2" {
		t.Errorf("with nobody left: %q", got)
	}
}

// The provider may have taken a mail whose answer was lost, so it must not go out again.
func TestAMailWithAnUnknownOutcomeIsNeverSentAgain(t *testing.T) {
	m := newMailing(t)
	m.add("one@example.test")
	m.out.before = func(domain.CampaignMail) error { return errors.New("connection reset by peer") }
	if err := m.trySend(); err == nil {
		t.Error("success was reported")
	}
	if got := m.text(`SELECT status || ' ' || (sent_at IS NULL) || ' ' || (send_error IS NOT NULL) FROM email_sends`); got != "pending true true" {
		t.Errorf("the send record says %q", got)
	}
	m.out.before = nil
	m.exec(`UPDATE email_campaigns SET status = 'draft' WHERE id = $1`, m.campaign)
	m.approve(m.campaign)
	_ = m.trySend()
	if got := m.out.addresses(); got != "" {
		t.Errorf("sent again to %s", got)
	}
}
