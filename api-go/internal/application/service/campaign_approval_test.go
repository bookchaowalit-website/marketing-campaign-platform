package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/repository"
	"github.com/google/uuid"
)

// member adds a person with a role to the organization.
func (m *mailing) member(role string) string {
	m.Helper()
	id := uuid.NewString()
	m.exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1::uuid, $1::text || '@example.test', $1::text, $2)`, id, "The "+role)
	m.exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, $3)`, m.org, id, role)
	return id
}

func (m *mailing) state(table, id string) string {
	m.Helper()
	return m.text(`SELECT status FROM `+table+` WHERE id = $1`, id)
}

// waiting is one campaign or post of a kind, ready to be submitted.
type waiting struct {
	kind, table, id string
	edits           []string
}

// kinds makes one draft of everything that goes out.
func (m *mailing) kinds() []waiting {
	m.Helper()
	ids := make([]string, 6)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	m.exec(`INSERT INTO sms_lists (id, org_id, name) VALUES ($1, $2, 'Phones')`, ids[0], m.org)
	m.exec(`INSERT INTO sms_campaigns (id, org_id, list_id, name, message_template) VALUES ($1, $2, $3, 'Text', 'Hello')`, ids[1], m.org, ids[0])
	m.exec(`INSERT INTO social_publish_accounts (id, organization_id, platform, platform_id, access_token, token_expiry) VALUES ($1, $2, 'linkedin', 'p', 'made-up', NOW() + INTERVAL '1 day')`, ids[2], m.org)
	m.exec(`INSERT INTO social_publish_posts (id, organization_id, account_id, platform, content) VALUES ($1, $2, $3, 'none', 'Hello')`, ids[3], m.org, ids[2])
	m.exec(`INSERT INTO social_posts (id, organization_id, content) VALUES ($1, $2, 'Hello')`, ids[4], m.org)
	return []waiting{
		{EmailApproval, "email_campaigns", m.campaign, []string{`subject = 'Other'`, `html_content = 'Other'`, `utm_source = 'other'`, `utm_content = 'other'`, `planned_budget = 5`, `schedule_time = NOW()`}},
		{SMSApproval, "sms_campaigns", ids[1], []string{`message_template = 'Other'`, `list_id = NULL`, `planned_budget = 5`, `scheduled_at = NOW()`}},
		{SocialPublishApproval, "social_publish_posts", ids[3], []string{`content = 'Other'`, `media_urls = '{https://example.test/a.png}'`, `scheduled_at = NOW()`}},
		{SocialPostApproval, "social_posts", ids[4], []string{`content = 'Other'`, `link_url = 'https://example.test'`}},
	}
}

func TestApprovalSteps(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	approvals := NewCampaignApprovalService(m.db)
	writer, viewer, admin := m.member("member"), m.member("viewer"), m.member("admin")
	stranger := newStranger(m)
	left := m.member("admin")
	m.exec(`UPDATE organization_members SET is_active = FALSE WHERE user_id = $1`, left)

	for _, w := range m.kinds() {
		t.Run(w.kind, func(t *testing.T) {
			m := *m
			m.T = t
			want := func(status string) {
				t.Helper()
				if got := m.state(w.table, w.id); got != status {
					t.Fatalf("status is %s, want %s", got, status)
				}
			}
			submit := func() {
				t.Helper()
				if err := approvals.Submit(ctx, w.kind, m.org, w.id, writer); err != nil {
					t.Fatal(err)
				}
				want("awaiting_approval")
			}
			refuse := func(err, reason error) {
				t.Helper()
				if !errors.Is(err, reason) {
					t.Fatalf("got %v, want %v", err, reason)
				}
			}

			refuse(approvals.Approve(ctx, w.kind, m.org, w.id, m.user), domain.ErrWrongState) // a draft
			submit()
			refuse(approvals.Submit(ctx, w.kind, m.org, w.id, writer), domain.ErrWrongState)
			for _, user := range []string{writer, viewer, stranger, left} {
				refuse(approvals.Approve(ctx, w.kind, m.org, w.id, user), domain.ErrMayNotApprove)
				refuse(approvals.Reject(ctx, w.kind, m.org, w.id, user, "no"), domain.ErrMayNotApprove)
			}
			// Another organization does not learn that the campaign exists.
			other := uuid.NewString()
			refuse(approvals.Submit(ctx, w.kind, other, w.id, stranger), domain.ErrNotFound)
			refuse(approvals.Approve(ctx, w.kind, other, w.id, stranger), domain.ErrNotFound)
			refuse(approvals.Reject(ctx, w.kind, other, w.id, stranger, "no"), domain.ErrNotFound)
			want("awaiting_approval")

			refuse(approvals.Reject(ctx, w.kind, m.org, w.id, admin, "  "), domain.ErrInvalidCampaign)
			if err := approvals.Reject(ctx, w.kind, m.org, w.id, admin, "wrong price"); err != nil {
				t.Fatal(err)
			}
			want("rejected")
			if got := m.text(`SELECT rejection_reason || ' ' || rejected_by::text FROM `+w.table+` WHERE id = $1`, w.id); got != "wrong price "+admin {
				t.Errorf("rejection: %s", got)
			}

			// Every edit of an approved campaign takes the approval back.
			for _, change := range w.edits {
				submit()
				if err := approvals.Approve(ctx, w.kind, m.org, w.id, admin); err != nil {
					t.Fatal(err)
				}
				want("approved")
				if got := m.text(`SELECT approved_by::text || ' ' || (approved_at > NOW() - INTERVAL '1 minute')::text || ' ' || submitted_by::text FROM `+w.table+` WHERE id = $1`, w.id); got != admin+" true "+writer {
					t.Errorf("approval: %s", got)
				}
				m.exec(`UPDATE `+w.table+` SET `+change+` WHERE id = $1`, w.id)
				want("draft")
				if got := m.text(`SELECT approved_by::text FROM `+w.table+` WHERE id = $1`, w.id); got != "" {
					t.Errorf("%s left the approval of %s", change, got)
				}
				if w.kind == SMSApproval {
					m.exec(`UPDATE sms_campaigns SET list_id = (SELECT id FROM sms_lists LIMIT 1) WHERE id = $1`, w.id)
				}
				if w.kind == EmailApproval {
					m.exec(`UPDATE email_campaigns SET utm_source = NULL, utm_content = NULL WHERE id = $1`, w.id)
				}
			}

			// The database itself lets nothing out without an approval.
			out := map[string]string{"email_campaigns": "sending", "sms_campaigns": "sending"}[w.table]
			if out == "" {
				out = "published"
			}
			if _, err := m.db.Exec(`UPDATE `+w.table+` SET status = $2 WHERE id = $1`, w.id, out); err == nil {
				t.Errorf("a draft became %s", out)
			}
		})
	}
}

// newStranger is the owner of another organization.
func newStranger(m *mailing) string {
	m.Helper()
	org, user := uuid.NewString(), uuid.NewString()
	m.exec(`INSERT INTO organizations (id, name, slug) VALUES ($1::uuid, 'Other', $1::text)`, org)
	m.exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1::uuid, $1::text || '@example.test', $1::text, 'Stranger')`, user)
	m.exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, org, user)
	return user
}

func TestNothingGoesOutWithoutApproval(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.add("one@example.test")
	kinds := m.kinds()
	sms := NewSMSService(repository.NewSMSListRepository(m.db), repository.NewSMSSubscriberRepository(m.db), repository.NewSMSCampaignRepository(m.db), repository.NewSMSLogRepository(m.db), nil)
	publisher := NewSocialPublishService(m.db, "", "")
	planner := NewSocialMediaService(m.db)
	account := uuid.NewString()
	m.exec(`INSERT INTO social_accounts (id, organization_id, platform, account_id, account_name) VALUES ($1, $2, 'facebook', 'page', 'Page')`, account, m.org)

	send := map[string]func(id string) error{
		EmailApproval:         func(id string) error { return m.campaigns.SendEmailCampaign(ctx, m.org, id) },
		SMSApproval:           func(id string) error { return sms.SendCampaign(ctx, m.org, id) },
		SocialPublishApproval: func(id string) error { return publisher.PublishPost(ctx, m.org, id) },
		SocialPostApproval:    func(id string) error { return planner.SchedulePost(ctx, m.org, id, account, time.Now().Add(time.Hour)) },
	}
	for _, w := range kinds {
		for _, status := range []string{"draft", "awaiting_approval", "rejected", "failed"} {
			m.exec(`UPDATE `+w.table+` SET status = $2 WHERE id = $1`, w.id, status)
			if err := send[w.kind](w.id); !errors.Is(err, domain.ErrNotApproved) {
				t.Errorf("%s that is %s: %v", w.kind, status, err)
			}
			if got := m.state(w.table, w.id); got != status {
				t.Errorf("%s: %s became %s", w.kind, status, got)
			}
		}
	}
	if len(m.out.mails) != 0 || m.text(`SELECT COUNT(*) FROM email_sends`) != "0" || m.text(`SELECT COUNT(*) FROM sms_logs`) != "0" || m.text(`SELECT COUNT(*) FROM social_post_schedules`) != "0" {
		t.Error("something went out")
	}
}

func TestAnApprovedCampaignGoesOutOnce(t *testing.T) {
	m := newMailing(t)
	m.add("one@example.test")
	m.approve(m.campaign)
	results := make(chan error, 4)
	for range cap(results) {
		go func() { results <- m.campaigns.SendEmailCampaign(context.Background(), m.org, m.campaign) }()
	}
	sent := 0
	for range cap(results) {
		if err := <-results; err == nil {
			sent++
		} else if !errors.Is(err, domain.ErrNotApproved) {
			t.Error(err)
		}
	}
	if sent != 1 || len(m.out.mails) != 1 {
		t.Errorf("%d requests sent %d mails, want one", sent, len(m.out.mails))
	}
	if got := m.state("email_campaigns", m.campaign); got != "sent" {
		t.Errorf("status %s", got)
	}
}

func TestAFailedCampaignNeedsANewApprovalAndCanBeSentAgain(t *testing.T) {
	m := newMailing(t)
	m.add("one@example.test")
	m.out.before = func(domain.CampaignMail) error { return notSent(errors.New("provider is down")) }
	if err := m.trySend(); err == nil {
		t.Fatal("a campaign without any mail counts as sent")
	}
	if got := m.state("email_campaigns", m.campaign); got != "failed" {
		t.Fatalf("status %s, want failed", got)
	}
	m.out.before = nil
	if err := m.campaigns.SendEmailCampaign(context.Background(), m.org, m.campaign); !errors.Is(err, domain.ErrNotApproved) {
		t.Errorf("sent again without a new approval: %v", err)
	}
	m.send()
	if got := m.out.addresses(); got != "one@example.test" {
		t.Errorf("sent to %q", got)
	}
}

func TestEditingACampaign(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	same := EmailCampaignInput{Name: "Launch", Subject: "Hello", HTMLContent: m.text(`SELECT html_content FROM email_campaigns`), ListIDs: []string{m.list}}
	second, err := m.people.CreateList(ctx, m.org, "Second", "")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		change func(*EmailCampaignInput)
		status string
	}{
		"nothing changed": {func(*EmailCampaignInput) {}, "approved"},
		"name only":       {func(in *EmailCampaignInput) { in.Name = "Launch 2" }, "approved"},
		"content":         {func(in *EmailCampaignInput) { in.HTMLContent = "<p>New</p>" }, "draft"},
		"budget":          {func(in *EmailCampaignInput) { in.PlannedBudget = 100 }, "draft"},
		"links": {func(in *EmailCampaignInput) {
			in.UTMSource, in.UTMMedium, in.UTMCampaign = "newsletter", "email", "coffee_202701_launch"
		}, "draft"},
		"one more list": {func(in *EmailCampaignInput) { in.ListIDs = []string{m.list, second.ID} }, "draft"},
		"another list":  {func(in *EmailCampaignInput) { in.ListIDs = []string{second.ID} }, "draft"},
	} {
		if _, err := m.people.UpdateCampaign(ctx, m.org, m.campaign, same); err != nil {
			t.Fatal(err)
		}
		m.approve(m.campaign)
		in := same
		c.change(&in)
		got, err := m.people.UpdateCampaign(ctx, m.org, m.campaign, in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.Status != c.status || got.PlannedBudget != in.PlannedBudget || strings.Join(got.ListIDs, " ") == "" {
			t.Errorf("%s: %s, budget %v, lists %v", name, got.Status, got.PlannedBudget, got.ListIDs)
		}
	}

	for name, change := range map[string]func(*EmailCampaignInput){
		"negative budget": func(in *EmailCampaignInput) { in.PlannedBudget = -1 },
		"half a UTM":      func(in *EmailCampaignInput) { in.UTMSource = "newsletter" },
	} {
		in := same
		change(&in)
		if _, err := m.people.UpdateCampaign(ctx, m.org, m.campaign, in); !errors.Is(err, domain.ErrInvalidCampaign) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := m.people.CreateCampaign(ctx, m.org, in); !errors.Is(err, domain.ErrInvalidCampaign) {
			t.Errorf("%s when created: %v", name, err)
		}
	}

	if _, err := m.people.UpdateCampaign(ctx, m.org, m.campaign, same); err != nil {
		t.Fatal(err)
	}
	m.add("one@example.test")
	m.send()
	if _, err := m.people.UpdateCampaign(ctx, m.org, m.campaign, same); !errors.Is(err, domain.ErrWrongState) {
		t.Errorf("a sent campaign was edited: %v", err)
	}
	if created, err := m.people.CreateCampaign(ctx, m.org, same); err != nil || created.PlannedBudget != 0 || created.Status != "draft" {
		t.Errorf("a new campaign: %+v %v", created, err)
	}
}

func TestThePlannedPostWaitsForItsApproval(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.kinds()
	publisher := NewSocialPublishService(m.db, "", "")
	approvals := NewCampaignApprovalService(m.db)
	approvals.AfterApproval(SocialPublishApproval, publisher.StartTimer)

	at := time.Now().Add(150 * time.Millisecond)
	post, err := publisher.CreatePost(ctx, m.org, m.text(`SELECT id FROM social_publish_accounts`), "Soon", nil, &at)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	if got := m.state("social_publish_posts", post.ID); got != "draft" {
		t.Fatalf("a planned post without approval became %s", got)
	}
	if err := approvals.Submit(ctx, SocialPublishApproval, m.org, post.ID, m.user); err != nil {
		t.Fatal(err)
	}
	if err := approvals.Approve(ctx, SocialPublishApproval, m.org, post.ID, m.user); err != nil {
		t.Fatal(err)
	}
	// No LinkedIn app is set up here, so it fails, which shows that the timer tried.
	for range 50 {
		if m.state("social_publish_posts", post.ID) == "failed" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("the approved post was not taken at its time: %s", m.state("social_publish_posts", post.ID))
}

func TestUTM(t *testing.T) {
	good := UTM{"newsletter", "email", "coffee-kit_202701_new-year", "button"}
	if err := good.check(); err != nil {
		t.Error(err)
	}
	if err := (UTM{}).check(); err != nil {
		t.Errorf("no UTM: %v", err)
	}
	for name, change := range map[string]func(*UTM){
		"upper case":        func(u *UTM) { u.Source = "Newsletter" },
		"space":             func(u *UTM) { u.Medium = "e mail" },
		"address":           func(u *UTM) { u.Content = "one@example.test" },
		"too long":          func(u *UTM) { u.Content = strings.Repeat("a", 101) },
		"line break":        func(u *UTM) { u.Content = "a\nb" },
		"no source":         func(u *UTM) { u.Source = "" },
		"campaign no month": func(u *UTM) { u.Campaign = "coffee_launch" },
		"campaign month 13": func(u *UTM) { u.Campaign = "coffee_202713_launch" },
		"campaign no topic": func(u *UTM) { u.Campaign = "coffee_202701_" },
	} {
		u := good
		change(&u)
		if err := u.check(); !errors.Is(err, domain.ErrInvalidCampaign) {
			t.Errorf("%s: %v", name, err)
		}
	}
	longest := good
	longest.Content = strings.Repeat("a", 100)
	if err := longest.check(); err != nil {
		t.Error(err)
	}

	const own = "utm_source=newsletter&utm_medium=email&utm_campaign=coffee-kit_202701_new-year&utm_content=button"
	for link, want := range map[string]string{
		"https://shop.example":                         "https://shop.example?" + own,
		"https://shop.example/a?b=1&c=%20x+y#top":      "https://shop.example/a?b=1&c=%20x+y&" + own + "#top",
		"https://shop.example/a?":                      "https://shop.example/a?" + own,
		"https://shop.example/a?b=1&":                  "https://shop.example/a?b=1&" + own,
		"https://shop.example/#/route?x=1":             "https://shop.example/?" + own + "#/route?x=1",
		"https://shop.example/?utm_source=own&UTM_Medium=x": "https://shop.example/?utm_source=own&UTM_Medium=x&utm_campaign=coffee-kit_202701_new-year&utm_content=button",
	} {
		if got := good.tag(link); got != want {
			t.Errorf("%s\n got %s\nwant %s", link, got, want)
		}
	}
}

func TestSentLinksCarryTheUTMAndStillCount(t *testing.T) {
	ctx := context.Background()
	m := newMailing(t)
	m.add("one@example.test")
	m.exec(`UPDATE email_campaigns SET utm_source = 'newsletter', utm_medium = 'email', utm_campaign = 'coffee_202701_launch'`)
	m.send()
	const want = "https://shop.example/?a=1&b=2&utm_source=newsletter&utm_medium=email&utm_campaign=coffee_202701_launch#top"
	send := m.text(`SELECT id FROM email_sends`)
	for link, known := range map[string]bool{want: true, "https://shop.example/?a=1&b=2#top": true, "https://shop.example/?a=1&utm_source=newsletter": false} {
		if ok, err := m.campaigns.LinkInCampaign(ctx, send, link); err != nil || ok != known {
			t.Errorf("%s: %v %v", link, ok, err)
		}
	}
	mail := m.out.mails[0]
	if !strings.Contains(mail.HTML, "utm_campaign%3Dcoffee_202701_launch%23top") {
		t.Errorf("the counted link has no UTM: %s", mail.HTML)
	}
	if strings.Contains(mail.UnsubscribeURL, "utm_") || !strings.Contains(mail.HTML, fmt.Sprintf("<a href=%q", mail.UnsubscribeURL)) {
		t.Errorf("the unsubscribe link was changed: %s", mail.HTML)
	}
}
