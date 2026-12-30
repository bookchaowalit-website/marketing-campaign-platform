package service

import (
	"context"
	"os"
	"testing"
	"time"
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
