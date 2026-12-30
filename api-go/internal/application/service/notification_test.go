package service

import (
	"context"
	"testing"

	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/repository"
	"github.com/google/uuid"
)

func TestWhoGetsWhichNotification(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.add("ann@example.test")
	writer, admin, left := m.member("member"), m.member("admin"), m.member("admin")
	m.exec(`UPDATE organization_members SET is_active = FALSE WHERE user_id = $1`, left)
	approvals := NewCampaignApprovalService(m.db)
	sms := NewSMSService(repository.NewSMSListRepository(m.db), repository.NewSMSSubscriberRepository(m.db), repository.NewSMSCampaignRepository(m.db), repository.NewSMSLogRepository(m.db), nil)
	publisher := NewSocialPublishService(m.db, "", "")
	t.Setenv("SMS_PROVIDER", "stub")

	people := map[string]string{writer: "writer", admin: "admin", left: "left", m.user: "owner"}
	// arrived returns and removes what came since the last call.
	arrived := func() map[string]string {
		t.Helper()
		rows, err := m.db.Query(`DELETE FROM notifications WHERE organization_id = $1 RETURNING user_id, type || ' | ' || title || ' | ' || message`, m.org)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]string{}
		for rows.Next() {
			var user, text string
			if err := rows.Scan(&user, &text); err != nil {
				t.Fatal(err)
			}
			if got[people[user]] != "" {
				t.Errorf("%s got two at once", people[user])
			}
			got[people[user]] = text
		}
		return got
	}
	want := func(step, text string, who ...string) {
		t.Helper()
		got := arrived()
		if len(got) != len(who) {
			t.Errorf("%s: got %v, want it for %v", step, got, who)
		}
		for _, name := range who {
			if got[name] != text {
				t.Errorf("%s: %s got %q, want %q", step, name, got[name], text)
			}
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	kinds := m.kinds()
	arrived()

	for _, w := range kinds {
		called, name := map[string]string{EmailApproval: "Email campaign", SMSApproval: "SMS campaign"}[w.kind], "Hello"
		switch w.kind {
		case EmailApproval:
			name = m.text(`SELECT name FROM email_campaigns WHERE id = $1`, w.id)
		case SMSApproval:
			name = "Text"
		default:
			called = "Social post"
		}
		must(approvals.Submit(ctx, w.kind, m.org, w.id, writer))
		want("submit", "approval_requested | "+called+" waits for approval | "+name, "admin", "owner")
		must(approvals.Reject(ctx, w.kind, m.org, w.id, admin, "wrong price"))
		want("reject", "rejected | "+called+" rejected | "+name+": wrong price", "writer")
		must(approvals.Submit(ctx, w.kind, m.org, w.id, writer))
		arrived()
		must(approvals.Approve(ctx, w.kind, m.org, w.id, admin))
		want("approve", "approved | "+called+" approved | "+name, "writer")

		switch w.kind {
		case EmailApproval:
			must(m.campaigns.SendEmailCampaign(ctx, m.org, w.id))
			want("send", "sent | Email campaign sent | "+name, "writer", "admin")
		case SMSApproval: // its list is empty
			if err := sms.SendCampaign(ctx, m.org, w.id); err == nil {
				t.Fatal("a campaign without anybody on its list was sent")
			}
			want("send", "failed | SMS campaign failed | "+name, "writer", "admin")
		case SocialPublishApproval: // no such platform
			if err := publisher.PublishPost(ctx, m.org, w.id); err == nil {
				t.Fatal("a post was published on no platform")
			}
			want("publish", "failed | Social post failed | "+name, "writer", "admin")
		}
	}

	// An edit that takes the approval back tells nobody; the next request does.
	m.exec(`UPDATE social_posts SET content = 'Other' WHERE organization_id = $1`, m.org)
	want("edit", "")

	// A plan waits for its approval from the start.
	m.exec(`INSERT INTO unified_campaignes (id, organization_id, name, channel_category, channel, created_by) VALUES ($1, $2, 'Plan', 'online', 'email', $3)`, uuid.NewString(), m.org, writer)
	want("plan", "approval_requested | Campaign plan waits for approval | Plan", "admin", "owner")
	m.exec(`UPDATE unified_campaignes SET approval_status = 'approved', approved_by = $2 WHERE organization_id = $1`, m.org, admin)
	want("plan approved", "approved | Campaign plan approved | Plan", "writer")
	m.exec(`UPDATE unified_campaignes SET spent = 5 WHERE organization_id = $1`, m.org)
	want("no change of state", "")

	// Somebody who is the only one to approve is reminded themselves.
	m.exec(`UPDATE organization_members SET is_active = FALSE WHERE user_id = $1`, admin)
	post := kinds[len(kinds)-1]
	must(approvals.Submit(ctx, post.kind, m.org, post.id, m.user))
	want("alone", "approval_requested | Social post waits for approval | Other", "owner")
}

func TestAnSMSCampaignThatReachedNobodyFailed(t *testing.T) {
	m := newMailing(t)
	sms := m.kinds()[1]
	campaigns := repository.NewSMSCampaignRepository(m.db)
	for name, c := range map[string]struct {
		sent, failed int
		want         string
	}{"all failed": {0, 3, "failed"}, "half": {1, 1, "sent"}, "all sent": {2, 0, "sent"}} {
		m.exec(`UPDATE sms_campaigns SET status = 'approved', approved_by = $2, approved_at = NOW() WHERE id = $1`, sms.id, m.user)
		m.exec(`UPDATE sms_campaigns SET status = 'sending' WHERE id = $1`, sms.id)
		if err := campaigns.UpdateSendStats(m.org, sms.id, c.sent, 0, c.failed, 0); err != nil {
			t.Fatal(err)
		}
		if got := m.state("sms_campaigns", sms.id); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
