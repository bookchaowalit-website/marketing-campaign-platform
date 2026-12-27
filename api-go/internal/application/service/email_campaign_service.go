package service

import (
	"os"
	"strings"
	"regexp"
	"net/url"
	"html"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/lib/pq"
	"github.com/google/uuid"
)

// EmailCampaignService handles email campaign sending, tracking, and A/B testing
type EmailCampaignService struct {
	db           *sql.DB
	emailService domain.EmailService
}

// NewEmailCampaignService creates a new email campaign service
func NewEmailCampaignService(db *sql.DB, emailService domain.EmailService) *EmailCampaignService {
	return &EmailCampaignService{
		db:           db,
		emailService: emailService,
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

// SendEmailCampaign sends an email campaign to all subscribers in linked lists
func (s *EmailCampaignService) SendEmailCampaign(ctx context.Context, orgID, campaignID string) error {
	// Get campaign
	var campaign domain.EmailCampaign
	err := s.db.QueryRowContext(ctx, `
		SELECT id, organization_id, name, subject, COALESCE(preview_text, ''), COALESCE(from_name, ''), COALESCE(from_email, ''), COALESCE(reply_to, ''),
			COALESCE(template_id::text, ''), COALESCE(html_content, ''), COALESCE(text_content, ''), campaign_type, status, recipient_count,
			sent_count, delivered_count, opened_count, clicked_count, bounced_count,
			unsubscribed_count, complained_count, open_rate, click_rate, bounce_rate, unsubscribe_rate,
			schedule_time, sent_at, tracking_enabled, google_analytics, COALESCE(utm_source, ''), COALESCE(utm_medium, ''), COALESCE(utm_campaign, '')
		FROM email_campaigns WHERE id = $1 AND organization_id = $2
	`, campaignID, orgID).Scan(
		&campaign.ID, &campaign.OrganizationID, &campaign.Name, &campaign.Subject,
		&campaign.PreviewText, &campaign.FromName, &campaign.FromEmail, &campaign.ReplyTo,
		&campaign.TemplateID, &campaign.HTMLContent, &campaign.TextContent, &campaign.CampaignType,
		&campaign.Status, &campaign.RecipientCount, &campaign.SentCount, &campaign.DeliveredCount,
		&campaign.OpenedCount, &campaign.ClickedCount, &campaign.BouncedCount,
		&campaign.UnsubscribedCount, &campaign.ComplainedCount, &campaign.OpenRate,
		&campaign.ClickRate, &campaign.BounceRate, &campaign.UnsubscribeRate,
		&campaign.ScheduleTime, &campaign.SentAt, &campaign.TrackingEnabled,
		&campaign.GoogleAnalytics, &campaign.UTMSource, &campaign.UTMMedium, &campaign.UTMCampaign,
	)
	if err != nil {
		return fmt.Errorf("campaign: %w", tenant.NotFound(err))
	}

	if campaign.Status != "draft" && campaign.Status != "scheduled" {
		return errors.New("campaign must be in draft or scheduled status to send")
	}
	_, stub := s.emailService.(*StubEmailService)
	if err := requireProvider(s.emailService != nil && !stub, "email", "EMAIL_PROVIDER"); err != nil {
		return err
	}

	// Get linked lists for this campaign
	rows, err := s.db.QueryContext(ctx, `
		SELECT ecl.list_id, el.name
		FROM email_campaign_lists ecl
		JOIN email_lists el ON ecl.list_id = el.id
		WHERE ecl.campaign_id = $1 AND el.organization_id = $2
	`, campaignID, orgID)
	if err != nil {
		return fmt.Errorf("failed to get campaign lists: %w", err)
	}
	defer rows.Close()

	var listIDs []string
	for rows.Next() {
		var listID, listName string
		if err := rows.Scan(&listID, &listName); err != nil {
			return fmt.Errorf("failed to scan list: %w", err)
		}
		listIDs = append(listIDs, listID)
	}

	if len(listIDs) == 0 {
		return errors.New("campaign has no linked lists")
	}

	// Update campaign status to sending
	_, err = s.db.ExecContext(ctx, `
		UPDATE email_campaigns SET status = 'sending', updated_at = NOW() WHERE id = $1
	`, campaignID)
	if err != nil {
		return fmt.Errorf("failed to update campaign status: %w", err)
	}

	// Get all active subscribers from the linked lists (deduplicated)
	subscriberRows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT es.id, es.email, COALESCE(es.first_name, ''), COALESCE(es.last_name, '')
		FROM email_subscribers es
		JOIN email_list_subscribers els ON es.id = els.subscriber_id
		WHERE els.list_id = ANY($1) AND es.status = 'active' AND es.organization_id = $2
	`, pq.Array(listIDs), orgID)
	if err != nil {
		s.db.ExecContext(ctx, `UPDATE email_campaigns SET status = 'failed', updated_at = NOW() WHERE id = $1`, campaignID)
		return fmt.Errorf("failed to get subscribers: %w", err)
	}
	defer subscriberRows.Close()

	type subscriber struct {
		id        string
		email     string
		firstName string
		lastName  string
	}

	var subscribers []subscriber
	for subscriberRows.Next() {
		var sub subscriber
		if err := subscriberRows.Scan(&sub.id, &sub.email, &sub.firstName, &sub.lastName); err != nil {
			continue
		}
		subscribers = append(subscribers, sub)
	}

	if len(subscribers) == 0 {
		s.db.ExecContext(ctx, `UPDATE email_campaigns SET status = 'failed', updated_at = NOW() WHERE id = $1`, campaignID)
		return errors.New("no active subscribers in linked lists")
	}

	// Update recipient count
	_, err = s.db.ExecContext(ctx, `
		UPDATE email_campaigns SET recipient_count = $1, updated_at = NOW() WHERE id = $2
	`, len(subscribers), campaignID)
	if err != nil {
		return fmt.Errorf("failed to update recipient count: %w", err)
	}

	// Send emails and create email_sends records
	sentCount := 0
	failedCount := 0
	now := time.Now()

	for _, sub := range subscribers {
		// Create email_sends record
		sendID := uuid.New().String()
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO email_sends (id, campaign_id, subscriber_id, status, created_at)
			VALUES ($1, $2, $3, 'pending', $4)
		`, sendID, campaignID, sub.id, now)
		if err != nil {
			// Skip if already exists (unique constraint)
			continue
		}

		// Send email via email service
		if s.emailService != nil {
			err = s.emailService.SendEmail(
				sub.email,
				sub.firstName+" "+sub.lastName,
				campaign.Subject,
				s.tracked(campaign.HTMLContent, sendID, campaign.TrackingEnabled),
				campaign.TextContent,
			)
		}

		if err != nil {
			// Update send record as failed
			s.db.ExecContext(ctx, `
				UPDATE email_sends SET status = 'bounced', send_error = $1, bounced_at = NOW()
				WHERE id = $2
			`, err.Error(), sendID)
			failedCount++
			continue
		}

		// Update send record as sent
		s.db.ExecContext(ctx, `
			UPDATE email_sends SET status = 'sent', sent_at = NOW() WHERE id = $1
		`, sendID)
		sentCount++

		// Create sent event
		s.db.ExecContext(ctx, `
			INSERT INTO email_events (organization_id, campaign_id, subscriber_id, event_type, email, created_at)
			VALUES ($1, $2, $3, 'sent', $4, NOW())
		`, campaign.OrganizationID, campaignID, sub.id, sub.email)
	}

	// Update campaign status and stats
	status := "sent"
	if failedCount > 0 && sentCount == 0 {
		status = "failed"
	}

	_, err = s.db.ExecContext(ctx, `
		UPDATE email_campaigns
		SET status = $1, sent_count = $2, sent_at = NOW(), updated_at = NOW()
		WHERE id = $3
	`, status, sentCount, campaignID)
	if err != nil {
		return fmt.Errorf("failed to update campaign stats: %w", err)
	}

	return nil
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
	if eventType == "unsubscribed" {
		if _, err := tx.ExecContext(ctx, `UPDATE email_subscribers SET status = 'unsubscribed', unsubscribed_at = NOW() WHERE id = $1`, subscriberID); err != nil {
			return fmt.Errorf("failed to unsubscribe: %w", err)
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

// SendABTestSample sends the A/B test to a random sample of subscribers
func (s *EmailCampaignService) SendABTestSample(ctx context.Context, orgID, testID string) error {
	var abTest ABTest
	err := s.db.QueryRowContext(ctx, `
		SELECT campaign_id_a, campaign_id_b, sample_size_percent, status
		FROM email_campaign_ab_tests abt WHERE abt.id = $1
			AND EXISTS (SELECT 1 FROM email_campaigns WHERE id = abt.campaign_id_a AND organization_id = $2)
			AND EXISTS (SELECT 1 FROM email_campaigns WHERE id = abt.campaign_id_b AND organization_id = $2)
	`, testID, orgID).Scan(&abTest.CampaignIDA, &abTest.CampaignIDB, &abTest.SampleSizePercent, &abTest.Status)
	if err != nil {
		return fmt.Errorf("A/B test: %w", tenant.NotFound(err))
	}

	if abTest.Status != "running" {
		return errors.New("A/B test is not running")
	}

	// Get all subscriber IDs from both campaigns' lists
	var listIDs []string
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT ecl.list_id
		FROM email_campaign_lists ecl
		WHERE ecl.campaign_id = $1 OR ecl.campaign_id = $2
	`, abTest.CampaignIDA, abTest.CampaignIDB)
	if err != nil {
		return fmt.Errorf("failed to get campaign lists: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var listID string
		if err := rows.Scan(&listID); err != nil {
			continue
		}
		listIDs = append(listIDs, listID)
	}

	if len(listIDs) == 0 {
		return errors.New("no linked lists found for A/B test campaigns")
	}

	// Get all active subscribers
	type subscriber struct {
		id        string
		email     string
		firstName string
		lastName  string
	}

	subscriberRows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT es.id, es.email, es.first_name, es.last_name
		FROM email_subscribers es
		JOIN email_list_subscribers els ON es.id = els.subscriber_id
		WHERE els.list_id = ANY($1) AND es.status = 'active' AND es.organization_id = $2
	`, pq.Array(listIDs), orgID)
	if err != nil {
		return fmt.Errorf("failed to get subscribers: %w", err)
	}
	defer subscriberRows.Close()

	var subscribers []subscriber
	for subscriberRows.Next() {
		var sub subscriber
		if err := subscriberRows.Scan(&sub.id, &sub.email, &sub.firstName, &sub.lastName); err != nil {
			continue
		}
		subscribers = append(subscribers, sub)
	}

	if len(subscribers) == 0 {
		return errors.New("no active subscribers found")
	}

	// Shuffle and split
	rand.Shuffle(len(subscribers), func(i, j int) {
		subscribers[i], subscribers[j] = subscribers[j], subscribers[i]
	})

	sampleSize := len(subscribers) * abTest.SampleSizePercent / 100
	if sampleSize < 2 {
		sampleSize = 2
	}
	halfSample := sampleSize / 2

	groupA := subscribers[:halfSample]
	groupB := subscribers[halfSample:sampleSize]

	// Send to group A
	for _, sub := range groupA {
		sendID := uuid.New().String()
		s.db.ExecContext(ctx, `
			INSERT INTO email_sends (id, campaign_id, subscriber_id, status, created_at)
			VALUES ($1, $2, $3, 'pending', NOW())
		`, sendID, abTest.CampaignIDA, sub.id)

		if s.emailService != nil {
			var campaign domain.EmailCampaign
			s.db.QueryRowContext(ctx, `
				SELECT id, name, subject, html_content, text_content FROM email_campaigns WHERE id = $1
			`, abTest.CampaignIDA).Scan(&campaign.ID, &campaign.Name, &campaign.Subject, &campaign.HTMLContent, &campaign.TextContent)

			s.emailService.SendEmail(sub.email, sub.firstName+" "+sub.lastName, campaign.Subject, campaign.HTMLContent, campaign.TextContent)
		}

		s.db.ExecContext(ctx, `
			UPDATE email_sends SET status = 'sent', sent_at = NOW() WHERE id = $1
		`, sendID)
	}

	// Send to group B
	for _, sub := range groupB {
		sendID := uuid.New().String()
		s.db.ExecContext(ctx, `
			INSERT INTO email_sends (id, campaign_id, subscriber_id, status, created_at)
			VALUES ($1, $2, $3, 'pending', NOW())
		`, sendID, abTest.CampaignIDB, sub.id)

		if s.emailService != nil {
			var campaign domain.EmailCampaign
			s.db.QueryRowContext(ctx, `
				SELECT id, name, subject, html_content, text_content FROM email_campaigns WHERE id = $1
			`, abTest.CampaignIDB).Scan(&campaign.ID, &campaign.Name, &campaign.Subject, &campaign.HTMLContent, &campaign.TextContent)

			s.emailService.SendEmail(sub.email, sub.firstName+" "+sub.lastName, campaign.Subject, campaign.HTMLContent, campaign.TextContent)
		}

		s.db.ExecContext(ctx, `
			UPDATE email_sends SET status = 'sent', sent_at = NOW() WHERE id = $1
		`, sendID)
	}

	return nil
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
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(ec.html_content, ''), COALESCE(ec.text_content, '')
		FROM email_sends es JOIN email_campaigns ec ON ec.id = es.campaign_id WHERE es.id = $1
	`, sendID).Scan(&htmlContent, &textContent)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A whole link, not the start of a longer one: https://shop.example must not allow https://shop.example.evil
	for _, found := range campaignLink.FindAllString(html.UnescapeString(htmlContent)+"\n"+textContent, -1) {
		if found == link || strings.TrimRight(found, ".,;:!?)") == link {
			return true, nil
		}
	}
	return false, nil
}

var campaignLink = regexp.MustCompile(`https?://[^\s"'<>]+`)

// tracked adds the pixel that reports an open and sends the links of a mail
// through the click counter. FRONTEND_URL is where recipients reach the API.
func (s *EmailCampaignService) tracked(content, sendID string, enabled bool) string {
	base := strings.TrimRight(os.Getenv("FRONTEND_URL"), "/")
	if !enabled || base == "" || content == "" {
		return content
	}
	base += "/api/go/v1/email/track"
	content = mailLink.ReplaceAllStringFunc(content, func(attribute string) string {
		quote := attribute[len(attribute)-1:]
		link := html.UnescapeString(attribute[strings.Index(attribute, quote)+1 : len(attribute)-1])
		return "href=" + quote + html.EscapeString(base+"/click?send_id="+sendID+"&url="+url.QueryEscape(link)) + quote
	})
	pixel := `<img src="` + base + `/open?send_id=` + sendID + `" width="1" height="1" alt="">`
	if end := strings.LastIndex(strings.ToLower(content), "</body>"); end >= 0 {
		return content[:end] + pixel + content[end:]
	}
	return content + pixel
}

var mailLink = regexp.MustCompile(`(?i)href=(?:"https?://[^"]+"|'https?://[^']+')`)
