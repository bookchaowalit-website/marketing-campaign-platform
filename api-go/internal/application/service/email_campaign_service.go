package service

import (
	"strings"
	"regexp"
	"net/url"
	"html"
	"log"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/google/uuid"
)

// EmailCampaignService handles email campaign sending, tracking, and A/B testing
type EmailCampaignService struct {
	db           *sql.DB
	emailService domain.EmailService
	links        *UnsubscribeLinks
}

// NewEmailCampaignService creates a new email campaign service
func NewEmailCampaignService(db *sql.DB, emailService domain.EmailService, links *UnsubscribeLinks) *EmailCampaignService {
	return &EmailCampaignService{
		db:           db,
		emailService: emailService,
		links:        links,
	}
}

// CampaignAnalytics represents analytics data for a campaign
type CampaignAnalytics struct {
	CampaignID       string  `json:"campaign_id"`
	CampaignName     string  `json:"campaign_name"`
	Status           string  `json:"status"`
	TotalSent        int     `json:"total_sent"`
	Delivered        int     `json:"delivered"`
	Opened           int     `json:"opened"`
	Clicked          int     `json:"clicked"`
	Bounced          int     `json:"bounced"`
	Unsubscribed     int     `json:"unsubscribed"`
	Complained       int     `json:"complained"`
	Pending          int     `json:"pending"`
	OpenRate         float64 `json:"open_rate"`
	ClickRate        float64 `json:"click_rate"`
	BounceRate       float64 `json:"bounce_rate"`
	UnsubscribeRate  float64 `json:"unsubscribe_rate"`
}

// ABTest represents an email A/B test
type ABTest struct {
	ID               string     `json:"id"`
	CampaignIDA      string     `json:"campaign_id_a"`
	CampaignIDB      string     `json:"campaign_id_b"`
	CampaignNameA    string     `json:"campaign_name_a"`
	CampaignNameB    string     `json:"campaign_name_b"`
	Status           string     `json:"status"`
	Winner           *string    `json:"winner"`
	TestMetric       string     `json:"test_metric"`
	SampleSizePercent int       `json:"sample_size_percent"`
	StartedAt        time.Time  `json:"started_at"`
	CompletedAt      *time.Time `json:"completed_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

// CreateABTestRequest represents the request to create an A/B test
type CreateABTestRequest struct {
	CampaignIDA       string `json:"campaign_id_a" binding:"required"`
	CampaignIDB       string `json:"campaign_id_b" binding:"required"`
	TestMetric        string `json:"test_metric"`
	SampleSizePercent int    `json:"sample_size_percent"`
}

// ===========================
// SEND EMAIL CAMPAIGN
// ===========================

// recipient is a person who gets a campaign.
type recipient struct{ id, email, firstName, lastName string }

// SendEmailCampaign sends an approved email campaign to everybody on its lists
// who may get it.
func (s *EmailCampaignService) SendEmailCampaign(ctx context.Context, orgID, campaignID string) error {
	campaign, subscribers, err := s.startSending(ctx, orgID, campaignID)
	if err != nil {
		return err
	}
	// From here on a closed browser tab must not leave the campaign half sent.
	ctx = context.WithoutCancel(ctx)

	// Send emails and create email_sends records
	sentCount, failedCount, unknownCount := 0, 0, 0

	for _, sub := range subscribers {
		// The person may have unsubscribed since the list was read, so the same
		// statement that records the mail checks again.
		var sendID string
		err := s.db.QueryRowContext(ctx, `
			INSERT INTO email_sends (id, campaign_id, subscriber_id, status, created_at)
			SELECT $1, $2, es.id, 'pending', NOW() FROM email_subscribers es
			WHERE es.id = $3 AND es.organization_id = $4 AND `+mayGetCampaignMail+`
			ON CONFLICT (campaign_id, subscriber_id) DO UPDATE SET status = 'pending', send_error = NULL, bounced_at = NULL
				WHERE email_sends.status = 'bounced' AND email_sends.sent_at IS NULL
			RETURNING id
		`, uuid.New().String(), campaignID, sub.id, orgID).Scan(&sendID)
		if errors.Is(err, sql.ErrNoRows) {
			continue // unsubscribed meanwhile, or this mail already went out
		}
		if err != nil {
			failedCount++
			continue
		}

		if err := s.sendOne(campaign, sub.id, sendID, sub.email, strings.TrimSpace(sub.firstName+" "+sub.lastName)); err != nil {
			// A refused mail is "bounced" and may be tried again. When the provider may
			// have taken it, the record stays "pending", which is never sent again.
			record, reason := `UPDATE email_sends SET status = 'bounced', send_error = $1, bounced_at = NOW() WHERE id = $2`, err.Error()
			if !certainlyNotSent(err) {
				record, reason = `UPDATE email_sends SET send_error = $1 WHERE id = $2`, "It is not known whether this mail went out, so it is not sent again: "+reason
				unknownCount++
			}
			if _, err := s.db.ExecContext(ctx, record, reason, sendID); err != nil {
				log.Printf("campaign %s: the failure of a mail was not saved: %v", campaignID, err)
			}
			failedCount++
			continue
		}

		sentCount++

		// Update send record as sent
		s.db.ExecContext(ctx, `
			UPDATE email_sends SET status = 'sent', sent_at = NOW() WHERE id = $1
		`, sendID)

		// Create sent event
		s.db.ExecContext(ctx, `
			INSERT INTO email_events (organization_id, campaign_id, subscriber_id, event_type, email, created_at)
			VALUES ($1, $2, $3, 'sent', $4, NOW())
		`, campaign.OrganizationID, campaignID, sub.id, sub.email)
	}

	// Update campaign status and stats. Mails of an earlier, interrupted try count in
	// sent_count. But when every mail that was left failed now, the campaign failed, so
	// it can be tried again.
	var status string
	err = s.db.QueryRowContext(ctx, `
		UPDATE email_campaigns c
		SET status = CASE WHEN $2::int > 0 OR ($3::int = 0 AND n.sent > 0) THEN 'sent' ELSE 'failed' END, sent_count = n.sent, sent_at = NOW(), updated_at = NOW()
		FROM (SELECT COUNT(*) AS sent FROM email_sends WHERE campaign_id = $1 AND sent_at IS NOT NULL) n
		WHERE c.id = $1 RETURNING c.status
	`, campaignID, sentCount, failedCount).Scan(&status)
	if err != nil {
		return fmt.Errorf("failed to update campaign stats: %w", err)
	}
	if status == "failed" {
		return fmt.Errorf("no mail is known to have gone out (%d failed, %d of them may have left)", failedCount, unknownCount)
	}

	return nil
}

// startSending checks an approved campaign and takes it for sending. The row
// stays locked from the first look to the new status, so what goes out is what
// was approved and a second request cannot send it again.
func (s *EmailCampaignService) startSending(ctx context.Context, orgID, campaignID string) (domain.EmailCampaign, []recipient, error) {
	var campaign domain.EmailCampaign
	fail := func(err error) (domain.EmailCampaign, []recipient, error) { return campaign, nil, err }

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `
		SELECT id, organization_id, name, subject, COALESCE(html_content, ''), COALESCE(text_content, ''), status, COALESCE(tracking_enabled, FALSE),
			COALESCE(utm_source, ''), COALESCE(utm_medium, ''), COALESCE(utm_campaign, ''), COALESCE(utm_content, '')
		FROM email_campaigns WHERE id = $1 AND organization_id = $2 FOR UPDATE
	`, campaignID, orgID).Scan(&campaign.ID, &campaign.OrganizationID, &campaign.Name, &campaign.Subject, &campaign.HTMLContent, &campaign.TextContent,
		&campaign.Status, &campaign.TrackingEnabled, &campaign.UTMSource, &campaign.UTMMedium, &campaign.UTMCampaign, &campaign.UTMContent)
	if err != nil {
		return fail(fmt.Errorf("campaign: %w", tenant.NotFound(err)))
	}
	if campaign.Status != "approved" {
		return fail(domain.ErrNotApproved)
	}
	_, stub := s.emailService.(*StubEmailService)
	if err := requireProvider(s.emailService != nil && !stub, "email", "EMAIL_PROVIDER"); err != nil {
		return fail(err)
	}
	// Without links nobody could unsubscribe, so nothing starts.
	if err := s.links.ready(); err != nil {
		return fail(err)
	}
	if strings.TrimSpace(campaign.HTMLContent) == "" && strings.TrimSpace(campaign.TextContent) == "" {
		return fail(errors.New("the campaign has no content"))
	}
	if err := campaignUTM(campaign).check(); err != nil {
		return fail(err)
	}

	var lists int
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM email_campaign_lists ecl JOIN email_lists el ON el.id = ecl.list_id
		WHERE ecl.campaign_id = $1 AND el.organization_id = $2
	`, campaignID, orgID).Scan(&lists)
	if err != nil {
		return fail(fmt.Errorf("failed to get campaign lists: %w", err))
	}
	if lists == 0 {
		return fail(errors.New("campaign has no linked lists"))
	}

	// One mail per address, also when it is stored twice with other letter case.
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT ON (LOWER(BTRIM(es.email))) es.id, es.email, COALESCE(es.first_name, ''), COALESCE(es.last_name, '')
		FROM email_subscribers es
		JOIN email_list_subscribers els ON es.id = els.subscriber_id
		JOIN email_campaign_lists ecl ON ecl.list_id = els.list_id
		JOIN email_lists el ON el.id = ecl.list_id AND el.organization_id = es.organization_id
		WHERE ecl.campaign_id = $1 AND es.organization_id = $2 AND `+mayGetCampaignMail+`
		ORDER BY LOWER(BTRIM(es.email)), es.created_at, es.id
	`, campaignID, orgID)
	if err != nil {
		return fail(fmt.Errorf("failed to get subscribers: %w", err))
	}
	defer rows.Close()
	var subscribers []recipient
	for rows.Next() {
		var sub recipient
		if err := rows.Scan(&sub.id, &sub.email, &sub.firstName, &sub.lastName); err != nil {
			return fail(fmt.Errorf("failed to read a subscriber: %w", err))
		}
		subscribers = append(subscribers, sub)
	}
	if err := rows.Err(); err != nil {
		return fail(fmt.Errorf("failed to get subscribers: %w", err))
	}
	if len(subscribers) == 0 {
		return fail(ErrNoRecipients)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE email_campaigns SET status = 'sending', recipient_count = $2, updated_at = NOW() WHERE id = $1
	`, campaignID, len(subscribers)); err != nil {
		return fail(fmt.Errorf("failed to update campaign status: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	return campaign, subscribers, nil
}

func campaignUTM(c domain.EmailCampaign) UTM {
	return UTM{c.UTMSource, c.UTMMedium, c.UTMCampaign, c.UTMContent}
}

// ErrNoRecipients means that everybody on the lists left or never agreed.
var ErrNoRecipients = errors.New("nobody on the lists of this campaign may get it: a person needs recorded consent and must not have unsubscribed")

// mayGetCampaignMail is the one rule for who may get a campaign mail. It reads
// the subscriber as "es".
const mayGetCampaignMail = `es.status = 'active' AND es.consent_state = 'granted' AND NOT EXISTS (
	SELECT 1 FROM email_suppressions x
	WHERE x.organization_id = es.organization_id AND x.email = LOWER(BTRIM(es.email)))`

// sendOne sends one mail with its unsubscribe link, or does not send it.
func (s *EmailCampaignService) sendOne(campaign domain.EmailCampaign, subscriberID, sendID, address, name string) error {
	link, err := s.links.address(UnsubscribeTarget{OrganizationID: campaign.OrganizationID, SubscriberID: subscriberID, SendID: sendID})
	if err != nil {
		return notSent(err)
	}
	// The unsubscribe link is added last, so the click counter does not touch it.
	htmlContent, textContent, err := withUnsubscribeLink(
		s.tracked(withUTM(campaign.HTMLContent, campaignUTM(campaign)), sendID, campaign.TrackingEnabled), campaign.TextContent, link)
	if err != nil {
		return notSent(err)
	}
	return s.emailService.SendCampaignMail(domain.CampaignMail{
		To: address, Name: name, Subject: campaign.Subject,
		HTML: htmlContent, Text: textContent, UnsubscribeURL: link,
	})
}

// ===========================
// TRACK EMAIL EVENT
// ===========================

// TrackOrganizationEmailEvent tracks an event that a signed-in user reports, so
// the send must belong to that user's organization.
func (s *EmailCampaignService) TrackOrganizationEmailEvent(ctx context.Context, orgID, sendID, eventType string, metadata map[string]string) error {
	var one int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM email_sends es
		JOIN email_campaigns ec ON ec.id = es.campaign_id
		WHERE es.id = $1 AND ec.organization_id = $2
	`, sendID, orgID).Scan(&one)
	if err != nil {
		return fmt.Errorf("send record: %w", tenant.NotFound(err))
	}
	return s.TrackEmailEvent(ctx, sendID, eventType, metadata)
}

// trackedEvent says where an event is kept. A person counts once per campaign,
// however often they open the mail or follow a link.
type trackedEvent struct {
	happened string // column of email_sends, set the first time
	counter  string // column of email_campaigns
	rate     string // column of email_campaigns, in percent of the mails sent
}

var trackedEvents = map[string]trackedEvent{
	"delivered":    {"delivered_at", "delivered_count", ""},
	"opened":       {"opened_at", "opened_count", "open_rate"},
	"clicked":      {"clicked_at", "clicked_count", "click_rate"},
	"bounced":      {"bounced_at", "bounced_count", "bounce_rate"},
	"unsubscribed": {"unsubscribed_at", "unsubscribed_count", "unsubscribe_rate"},
	"complained":   {"complained_at", "complained_count", ""},
}

// TrackEmailEvent tracks an email event (open, click, bounce, unsubscribe). The
// tracking pixel and link are public, so the organization comes from the send
// record and never from the request.
func (s *EmailCampaignService) TrackEmailEvent(ctx context.Context, sendID string, eventType string, metadata map[string]string) error {
	event, known := trackedEvents[eventType]
	if !known {
		return fmt.Errorf("unknown event type: %s", eventType)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The lock makes two events of one mail wait for each other, so a person is counted once.
	var campaignID, subscriberID, orgID, email string
	var before bool
	err = tx.QueryRowContext(ctx, `
		SELECT s.campaign_id, s.subscriber_id, c.organization_id, p.email, s.`+event.happened+` IS NOT NULL
		FROM email_sends s
		JOIN email_campaigns c ON c.id = s.campaign_id
		JOIN email_subscribers p ON p.id = s.subscriber_id AND p.organization_id = c.organization_id
		WHERE s.id = $1
		FOR UPDATE OF s
	`, sendID).Scan(&campaignID, &subscriberID, &orgID, &email, &before)
	if err != nil {
		return fmt.Errorf("send record not found: %w", err)
	}

	text := func(name string) sql.NullString { return sql.NullString{String: metadata[name], Valid: metadata[name] != ""} }
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO email_events (organization_id, campaign_id, subscriber_id, event_type, email, url, ip_address, user_agent, bounce_type, bounce_reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())
	`, orgID, campaignID, subscriberID, eventType, email, text("url"), text("ip_address"), text("user_agent"), text("bounce_type"), text("bounce_reason")); err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}
	if before {
		return tx.Commit()
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE email_sends SET status = $2, `+event.happened+` = NOW(),
			bounce_type = COALESCE($3, bounce_type), bounce_reason = COALESCE($4, bounce_reason)
		WHERE id = $1
	`, sendID, eventType, text("bounce_type"), text("bounce_reason")); err != nil {
		return fmt.Errorf("failed to update send record: %w", err)
	}
	// Someone who reports the mail as spam does not want the next one either.
	if eventType == "unsubscribed" || eventType == "complained" {
		if err := stopCampaignMail(ctx, tx, orgID, subscriberID, eventType); err != nil {
			return err
		}
	}
	rate := ""
	if event.rate != "" {
		rate = ", " + event.rate + " = LEAST(100, (COALESCE(" + event.counter + ", 0) + 1) * 100.0 / GREATEST(sent_count, 1))"
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE email_campaigns SET `+event.counter+` = COALESCE(`+event.counter+`, 0) + 1`+rate+`, updated_at = NOW() WHERE id = $1
	`, campaignID); err != nil {
		return fmt.Errorf("failed to update the campaign: %w", err)
	}
	return tx.Commit()
}

// stopCampaignMail takes a person out of every campaign of the organization. The
// database keeps the address in email_suppressions, see migration 020.
func stopCampaignMail(ctx context.Context, tx *sql.Tx, orgID, subscriberID, reason string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE email_subscribers p SET status = $3, unsubscribed_at = COALESCE(p.unsubscribed_at, NOW()), updated_at = NOW()
		FROM email_subscribers me
		WHERE me.id = $1 AND me.organization_id = $2
			AND p.organization_id = $2 AND LOWER(BTRIM(p.email)) = LOWER(BTRIM(me.email))
			AND p.status NOT IN ('unsubscribed', 'complained')
	`, subscriberID, orgID, reason)
	if err != nil {
		return fmt.Errorf("failed to unsubscribe: %w", err)
	}
	return nil
}

// CheckUnsubscribe tells whether a link is good and whether the person already
// left. It changes nothing: mail scanners open every link.
func (s *EmailCampaignService) CheckUnsubscribe(ctx context.Context, signed string) (already bool, err error) {
	target, err := s.links.Read(signed)
	if err != nil {
		return false, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT es.status IN ('unsubscribed', 'complained') FROM email_subscribers es WHERE es.id = $1 AND es.organization_id = $2
	`, target.SubscriberID, target.OrganizationID).Scan(&already)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrInvalidUnsubscribeLink
	}
	return already, err
}

// Unsubscribe takes the person behind a link out. Calling it again is harmless.
func (s *EmailCampaignService) Unsubscribe(ctx context.Context, signed string) error {
	if _, err := s.CheckUnsubscribe(ctx, signed); err != nil {
		return err
	}
	target, err := s.links.Read(signed)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := stopCampaignMail(ctx, tx, target.OrganizationID, target.SubscriberID, "unsubscribed"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// The number on the campaign is only a number: the person is out already.
	if err := s.TrackOrganizationEmailEvent(ctx, target.OrganizationID, target.SendID, "unsubscribed", nil); err != nil && !errors.Is(err, domain.ErrNotFound) {
		log.Printf("unsubscribe: the campaign count was not updated: %v", err)
	}
	return nil
}

// ===========================
// GET CAMPAIGN ANALYTICS
// ===========================

// GetCampaignAnalytics returns analytics data for a campaign
func (s *EmailCampaignService) GetCampaignAnalytics(ctx context.Context, orgID, campaignID string) (*CampaignAnalytics, error) {
	var analytics CampaignAnalytics

	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, status,
			COALESCE(sent_count, 0), COALESCE(delivered_count, 0),
			COALESCE(opened_count, 0), COALESCE(clicked_count, 0),
			COALESCE(bounced_count, 0), COALESCE(unsubscribed_count, 0),
			COALESCE(complained_count, 0),
			COALESCE(open_rate, 0), COALESCE(click_rate, 0),
			COALESCE(bounce_rate, 0), COALESCE(unsubscribe_rate, 0)
		FROM email_campaigns WHERE id = $1 AND organization_id = $2
	`, campaignID, orgID).Scan(
		&analytics.CampaignID, &analytics.CampaignName, &analytics.Status,
		&analytics.TotalSent, &analytics.Delivered,
		&analytics.Opened, &analytics.Clicked,
		&analytics.Bounced, &analytics.Unsubscribed,
		&analytics.Complained,
		&analytics.OpenRate, &analytics.ClickRate,
		&analytics.BounceRate, &analytics.UnsubscribeRate,
	)
	if err != nil {
		return nil, fmt.Errorf("campaign: %w", tenant.NotFound(err))
	}

	// Also get pending count from email_sends
	err = s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM email_sends WHERE campaign_id = $1 AND status = 'pending'
	`, campaignID).Scan(&analytics.Pending)
	if err != nil {
		analytics.Pending = 0
	}

	return &analytics, nil
}

// ===========================
// A/B TESTING
// ===========================

// CreateABTest creates an A/B test between two campaigns
func (s *EmailCampaignService) CreateABTest(ctx context.Context, orgID string, req CreateABTestRequest) (*ABTest, error) {
	// Validate campaigns exist and are in draft status
	var statusA, statusB, nameA, nameB string
	err := s.db.QueryRowContext(ctx, `SELECT status, name FROM email_campaigns WHERE id = $1 AND organization_id = $2`, req.CampaignIDA, orgID).Scan(&statusA, &nameA)
	if err != nil {
		return nil, fmt.Errorf("campaign A: %w", tenant.NotFound(err))
	}
	err = s.db.QueryRowContext(ctx, `SELECT status, name FROM email_campaigns WHERE id = $1 AND organization_id = $2`, req.CampaignIDB, orgID).Scan(&statusB, &nameB)
	if err != nil {
		return nil, fmt.Errorf("campaign B: %w", tenant.NotFound(err))
	}

	if statusA != "draft" || statusB != "draft" {
		return nil, errors.New("both campaigns must be in draft status")
	}

	testMetric := req.TestMetric
	if testMetric == "" {
		testMetric = "open_rate"
	}
	sampleSize := req.SampleSizePercent
	if sampleSize <= 0 || sampleSize > 100 {
		sampleSize = 20
	}

	abTest := &ABTest{
		ID:                uuid.New().String(),
		CampaignIDA:       req.CampaignIDA,
		CampaignIDB:       req.CampaignIDB,
		CampaignNameA:     nameA,
		CampaignNameB:     nameB,
		Status:            "running",
		TestMetric:        testMetric,
		SampleSizePercent: sampleSize,
		StartedAt:         time.Now(),
		CreatedAt:         time.Now(),
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO email_campaign_ab_tests (id, campaign_id_a, campaign_id_b, status, test_metric, sample_size_percent, started_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, abTest.ID, abTest.CampaignIDA, abTest.CampaignIDB, abTest.Status, abTest.TestMetric, abTest.SampleSizePercent, abTest.StartedAt, abTest.CreatedAt, abTest.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create A/B test: %w", err)
	}

	return abTest, nil
}

// ListABTests returns all A/B tests for an organization
func (s *EmailCampaignService) ListABTests(ctx context.Context, orgID string) ([]*ABTest, error) {
	query := `
		SELECT abt.id, abt.campaign_id_a, abt.campaign_id_b, abt.status, abt.winner,
			abt.test_metric, abt.sample_size_percent, abt.started_at, abt.completed_at, abt.created_at,
			ca.name, cb.name
		FROM email_campaign_ab_tests abt
		JOIN email_campaigns ca ON abt.campaign_id_a = ca.id
		JOIN email_campaigns cb ON abt.campaign_id_b = cb.id
		WHERE ca.organization_id = $1 AND cb.organization_id = $1
		ORDER BY abt.created_at DESC
	`
	rows, err := s.db.QueryContext(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tests []*ABTest
	for rows.Next() {
		var t ABTest
		err := rows.Scan(&t.ID, &t.CampaignIDA, &t.CampaignIDB, &t.Status, &t.Winner,
			&t.TestMetric, &t.SampleSizePercent, &t.StartedAt, &t.CompletedAt, &t.CreatedAt,
			&t.CampaignNameA, &t.CampaignNameB)
		if err != nil {
			return nil, err
		}
		tests = append(tests, &t)
	}
	return tests, nil
}

// CompleteABTest analyzes the results and declares a winner
func (s *EmailCampaignService) CompleteABTest(ctx context.Context, orgID, testID string) (*ABTest, error) {
	var abTest ABTest
	err := s.db.QueryRowContext(ctx, `
		SELECT id, campaign_id_a, campaign_id_b, status, winner, test_metric,
			sample_size_percent, started_at, completed_at, created_at
		FROM email_campaign_ab_tests abt WHERE abt.id = $1
			AND EXISTS (SELECT 1 FROM email_campaigns WHERE id = abt.campaign_id_a AND organization_id = $2)
			AND EXISTS (SELECT 1 FROM email_campaigns WHERE id = abt.campaign_id_b AND organization_id = $2)
	`, testID, orgID).Scan(
		&abTest.ID, &abTest.CampaignIDA, &abTest.CampaignIDB, &abTest.Status,
		&abTest.Winner, &abTest.TestMetric, &abTest.SampleSizePercent,
		&abTest.StartedAt, &abTest.CompletedAt, &abTest.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("A/B test: %w", tenant.NotFound(err))
	}

	if abTest.Status == "completed" {
		return nil, errors.New("A/B test is already completed")
	}

	// Get stats for both campaigns
	var openA, clickA, sentA, deliveredA int
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(opened_count, 0), COALESCE(clicked_count, 0), COALESCE(sent_count, 0), COALESCE(delivered_count, 0)
		FROM email_campaigns WHERE id = $1
	`, abTest.CampaignIDA).Scan(&openA, &clickA, &sentA, &deliveredA)
	if err != nil {
		return nil, fmt.Errorf("failed to get campaign A stats: %w", err)
	}

	var openB, clickB, sentB, deliveredB int
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(opened_count, 0), COALESCE(clicked_count, 0), COALESCE(sent_count, 0), COALESCE(delivered_count, 0)
		FROM email_campaigns WHERE id = $1
	`, abTest.CampaignIDB).Scan(&openB, &clickB, &sentB, &deliveredB)
	if err != nil {
		return nil, fmt.Errorf("failed to get campaign B stats: %w", err)
	}

	// Without delivery reports from the provider, the mails sent are the base.
	if deliveredA == 0 && deliveredB == 0 {
		deliveredA, deliveredB = sentA, sentB
	}
	// A winner needs mail on both sides; without it there is nothing to compare.
	if deliveredA == 0 || deliveredB == 0 {
		return nil, errors.New("both campaigns need sent emails before the test can be completed")
	}
	rateA, rateB := float64(openA)/float64(deliveredA), float64(openB)/float64(deliveredB)
	if abTest.TestMetric == "click_rate" {
		rateA, rateB = float64(clickA)/float64(deliveredA), float64(clickB)/float64(deliveredB)
	}
	var winner *string // nil: a tie
	if rateA != rateB {
		side := "A"
		if rateB > rateA {
			side = "B"
		}
		winner = &side
	}

	now := time.Now()

	// Update A/B test
	_, err = s.db.ExecContext(ctx, `
		UPDATE email_campaign_ab_tests
		SET status = 'completed', winner = $1, completed_at = $2, updated_at = NOW()
		WHERE id = $3
	`, winner, now, testID)
	if err != nil {
		return nil, fmt.Errorf("failed to update A/B test: %w", err)
	}

	// The winner counts as sent and the other one is cancelled. After a tie both stay as they are.
	if winner != nil {
		winnerID, loserID := abTest.CampaignIDA, abTest.CampaignIDB
		if *winner == "B" {
			winnerID, loserID = loserID, winnerID
		}
		if _, err = s.db.ExecContext(ctx, `
			UPDATE email_campaigns SET status = CASE WHEN id = $1 THEN 'sent' ELSE 'cancelled' END, updated_at = NOW()
			WHERE id IN ($1, $2) AND organization_id = $3
		`, winnerID, loserID, orgID); err != nil {
			return nil, fmt.Errorf("failed to update the campaigns: %w", err)
		}
	}

	abTest.Status = "completed"
	abTest.Winner = winner
	abTest.CompletedAt = &now

	return &abTest, nil
}

// LinkInCampaign tells whether a send's own mail holds the link. The click route
// is public and redirects, so any other address would lend our name to it.
func (s *EmailCampaignService) LinkInCampaign(ctx context.Context, sendID, link string) (bool, error) {
	parsed, err := url.Parse(link)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return false, nil
	}
	if _, err := uuid.Parse(sendID); err != nil {
		return false, nil
	}
	var htmlContent, textContent string
	var utm UTM
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(ec.html_content, ''), COALESCE(ec.text_content, ''),
			COALESCE(ec.utm_source, ''), COALESCE(ec.utm_medium, ''), COALESCE(ec.utm_campaign, ''), COALESCE(ec.utm_content, '')
		FROM email_sends es JOIN email_campaigns ec ON ec.id = es.campaign_id WHERE es.id = $1
	`, sendID).Scan(&htmlContent, &textContent, &utm.Source, &utm.Medium, &utm.Campaign, &utm.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A whole link, not the start of a longer one: https://shop.example must not allow https://shop.example.evil
	// The links of the HTML are read with the rule that rewrote them, so an apostrophe
	// inside a quoted address does not cut it short.
	links := campaignLink.FindAllString(textContent, -1)
	for _, attribute := range mailLink.FindAllString(htmlContent, -1) {
		_, link := hrefLink(attribute)
		links = append(links, link)
	}
	for _, found := range links {
		for _, own := range []string{found, strings.TrimRight(found, ".,;:!?)")} {
			if own == link || utm.tag(own) == link {
				return true, nil
			}
		}
	}
	return false, nil
}

var campaignLink = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)

// tracked adds the pixel that reports an open and sends the links of a mail
// through the click counter. FRONTEND_URL is where recipients reach the API.
func (s *EmailCampaignService) tracked(content, sendID string, enabled bool) string {
	base := publicBase()
	if !enabled || base == "" || content == "" {
		return content
	}
	base += "/api/go/v1/email/track"
	content = replaceLinks(content, func(link string) string {
		return base + "/click?send_id=" + sendID + "&url=" + url.QueryEscape(link)
	})
	pixel := `<img src="` + base + `/open?send_id=` + sendID + `" width="1" height="1" alt="">`
	if end := strings.LastIndex(strings.ToLower(content), "</body>"); end >= 0 {
		return content[:end] + pixel + content[end:]
	}
	return content + pixel
}

// withUTM adds the UTM fields to the links that the click counter counts.
func withUTM(content string, utm UTM) string {
	if utm == (UTM{}) {
		return content
	}
	return replaceLinks(content, utm.tag)
}

// replaceLinks changes the address of every web link of a mail.
func replaceLinks(content string, change func(link string) string) string {
	return mailLink.ReplaceAllStringFunc(content, func(attribute string) string {
		quote, link := hrefLink(attribute)
		return "href=" + quote + html.EscapeString(change(link)) + quote
	})
}

// hrefLink takes apart what mailLink found.
func hrefLink(attribute string) (quote, link string) {
	quote = attribute[len(attribute)-1:]
	return quote, html.UnescapeString(attribute[strings.Index(attribute, quote)+1 : len(attribute)-1])
}

var mailLink = regexp.MustCompile(`(?i)href=(?:"https?://[^"]+"|'https?://[^']+')`)
