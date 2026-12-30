package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/lib/pq"
)

// approvalKind is one kind of thing that goes out to the public. The names are
// constants of this file and never come from a request.
type approvalKind struct {
	table, organization string
	// ready checks the locked row before somebody is asked to approve it.
	ready func(ctx context.Context, tx *sql.Tx, id string) error
}

// The kinds that need an approval before they go out.
const (
	EmailApproval         = "email campaign"
	SMSApproval           = "SMS campaign"
	SocialPublishApproval = "social post to publish"
	SocialPostApproval    = "social post"
)

var approvalKinds = map[string]approvalKind{
	EmailApproval:         {"email_campaigns", "organization_id", emailCampaignReady},
	SMSApproval:           {"sms_campaigns", "org_id", smsCampaignReady},
	SocialPublishApproval: {"social_publish_posts", "organization_id", nil},
	SocialPostApproval:    {"social_posts", "organization_id", nil},
}

// CampaignApprovalService moves campaigns and posts from draft to approved or
// rejected. The database takes an approval back when the content changes.
type CampaignApprovalService struct {
	db       *sql.DB
	approved map[string]func(ctx context.Context, orgID, id string)
}

// NewCampaignApprovalService creates the service for every kind of campaign.
func NewCampaignApprovalService(db *sql.DB) *CampaignApprovalService {
	return &CampaignApprovalService{db: db, approved: map[string]func(context.Context, string, string){}}
}

// AfterApproval runs then when something of this kind was approved, for example
// to start the timer of a planned post.
func (s *CampaignApprovalService) AfterApproval(kind string, then func(ctx context.Context, orgID, id string)) {
	s.approved[kind] = then
}

// MayApprove tells whether the user is an active owner or admin of the organization.
func (s *CampaignApprovalService) MayApprove(ctx context.Context, orgID, userID string) (bool, error) {
	return mayApprove(ctx, s.db, orgID, userID)
}

func mayApprove(ctx context.Context, db tenant.Queryer, orgID, userID string) (bool, error) {
	var may bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM organization_members
			WHERE organization_id = $1 AND user_id = $2 AND is_active AND role IN ('owner', 'admin'))
	`, orgID, userID).Scan(&may)
	return may, err
}

// Submit asks for an approval.
func (s *CampaignApprovalService) Submit(ctx context.Context, kind, orgID, id, userID string) error {
	return s.move(ctx, kind, orgID, id, func(tx *sql.Tx, k approvalKind, status string, approved bool) error {
		switch {
		case status == "draft", status == "rejected", status == "failed", status == "scheduled" && !approved:
		default:
			return wrongState(kind, status, "submitted")
		}
		if k.ready != nil {
			if err := k.ready(ctx, tx, id); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE `+k.table+` SET status = 'awaiting_approval', submitted_by = $2, submitted_at = NOW(), approved_by = NULL, approved_at = NULL,
				rejected_by = NULL, rejected_at = NULL, rejection_reason = NULL, updated_at = NOW()
			WHERE id = $1
		`, id, userID)
		return err
	})
}

// Approve lets a campaign go out.
func (s *CampaignApprovalService) Approve(ctx context.Context, kind, orgID, id, userID string) error {
	err := s.decide(ctx, kind, orgID, id, userID, "approved", func(tx *sql.Tx, k approvalKind) error {
		_, err := tx.ExecContext(ctx, `
			UPDATE `+k.table+` SET status = 'approved', approved_by = $2, approved_at = NOW(), updated_at = NOW() WHERE id = $1
		`, id, userID)
		return err
	})
	if err != nil {
		return err
	}
	if then := s.approved[kind]; then != nil {
		then(context.WithoutCancel(ctx), orgID, id)
	}
	return nil
}

const longestReason = 1000

// Reject sends a campaign back with the reason.
func (s *CampaignApprovalService) Reject(ctx context.Context, kind, orgID, id, userID, reason string) error {
	reason = strings.TrimSpace(reason)
	return s.decide(ctx, kind, orgID, id, userID, "rejected", func(tx *sql.Tx, k approvalKind) error {
		if reason == "" || utf8.RuneCountInString(reason) > longestReason {
			return fmt.Errorf("%w: a rejection needs a reason of at most %d characters", domain.ErrInvalidCampaign, longestReason)
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE `+k.table+` SET status = 'rejected', rejected_by = $2, rejected_at = NOW(), rejection_reason = $3, updated_at = NOW() WHERE id = $1
		`, id, userID, reason)
		return err
	})
}

func (s *CampaignApprovalService) decide(ctx context.Context, kind, orgID, id, userID, step string, write func(*sql.Tx, approvalKind) error) error {
	return s.move(ctx, kind, orgID, id, func(tx *sql.Tx, k approvalKind, status string, _ bool) error {
		may, err := mayApprove(ctx, tx, orgID, userID)
		if err != nil {
			return err
		}
		if !may {
			return domain.ErrMayNotApprove
		}
		if status != "awaiting_approval" {
			return wrongState(kind, status, step)
		}
		return write(tx, k)
	})
}

func wrongState(kind, status, step string) error {
	return fmt.Errorf("%w: the %s is %q and cannot be %s", domain.ErrWrongState, kind, status, step)
}

// move locks the row, so that two people cannot decide at once and nobody can
// edit what is being approved.
func (s *CampaignApprovalService) move(ctx context.Context, kind, orgID, id string, step func(tx *sql.Tx, k approvalKind, status string, approved bool) error) error {
	k, known := approvalKinds[kind]
	if !known {
		return fmt.Errorf("unknown kind of campaign: %s", kind)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var approved bool
	err = tx.QueryRowContext(ctx, `
		SELECT status, approved_at IS NOT NULL FROM `+k.table+` WHERE id = $1 AND `+k.organization+` = $2 FOR UPDATE
	`, id, orgID).Scan(&status, &approved)
	if err != nil {
		return tenant.NotFound(err)
	}
	if err := step(tx, k, status, approved); err != nil {
		return err
	}
	return tx.Commit()
}

func emailCampaignReady(ctx context.Context, tx *sql.Tx, id string) error {
	var utm UTM
	var hasContent, hasList bool
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(utm_source, ''), COALESCE(utm_medium, ''), COALESCE(utm_campaign, ''), COALESCE(utm_content, ''),
			BTRIM(COALESCE(html_content, '') || COALESCE(text_content, '')) <> '',
			EXISTS (SELECT 1 FROM email_campaign_lists WHERE campaign_id = c.id)
		FROM email_campaigns c WHERE id = $1
	`, id).Scan(&utm.Source, &utm.Medium, &utm.Campaign, &utm.Content, &hasContent, &hasList)
	if err != nil {
		return err
	}
	if !hasContent {
		return fmt.Errorf("%w: it has no content", domain.ErrInvalidCampaign)
	}
	if !hasList {
		return fmt.Errorf("%w: it has no list", domain.ErrInvalidCampaign)
	}
	return utm.check()
}

func smsCampaignReady(ctx context.Context, tx *sql.Tx, id string) error {
	var ready bool
	err := tx.QueryRowContext(ctx, `SELECT list_id IS NOT NULL AND BTRIM(message_template) <> '' FROM sms_campaigns WHERE id = $1`, id).Scan(&ready)
	if err != nil {
		return err
	}
	if !ready {
		return fmt.Errorf("%w: it needs a list and a message", domain.ErrInvalidCampaign)
	}
	return nil
}

// ===========================
// EDIT AN EMAIL CAMPAIGN
// ===========================

// EmailCampaignInput is what a person may set on an email campaign.
type EmailCampaignInput struct {
	Name          string   `json:"name" binding:"required,max=255"`
	Subject       string   `json:"subject" binding:"required,max=500"`
	FromName      string   `json:"from_name" binding:"max=255"`
	FromEmail     string   `json:"from_email" binding:"max=255"`
	HTMLContent   string   `json:"html_content"`
	ListIDs       []string `json:"list_ids"`
	UTMSource     string   `json:"utm_source"`
	UTMMedium     string   `json:"utm_medium"`
	UTMCampaign   string   `json:"utm_campaign"`
	UTMContent    string   `json:"utm_content"`
	PlannedBudget float64  `json:"planned_budget"`
}

const largestBudget = 999_999_999_999

func checkBudget(amount float64) error {
	if !(amount >= 0 && amount <= largestBudget) {
		return fmt.Errorf("%w: the planned budget must be 0 or more", domain.ErrInvalidCampaign)
	}
	return nil
}

func (in EmailCampaignInput) check() error {
	if err := (UTM{in.UTMSource, in.UTMMedium, in.UTMCampaign, in.UTMContent}).check(); err != nil {
		return err
	}
	return checkBudget(in.PlannedBudget)
}

func linkLists(ctx context.Context, tx *sql.Tx, orgID, campaignID string, listIDs []string) error {
	for _, listID := range listIDs {
		if err := tenant.RequireOwned(ctx, tx, tenant.EmailLists, orgID, listID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO email_campaign_lists (campaign_id, list_id) VALUES ($1, $2) ON CONFLICT (campaign_id, list_id) DO NOTHING
		`, campaignID, listID); err != nil {
			return err
		}
	}
	return nil
}

// UpdateCampaign changes a campaign that has not gone out. The database returns
// it to draft when the content, the audience, the links or the budget changed.
func (s *EmailMarketingService) UpdateCampaign(ctx context.Context, orgID, id string, in EmailCampaignInput) (*domain.EmailCampaign, error) {
	if err := in.check(); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM email_campaigns WHERE id = $1 AND organization_id = $2 FOR UPDATE`, id, orgID).Scan(&status); err != nil {
		return nil, tenant.NotFound(err)
	}
	if status == "sending" || status == "sent" || status == "cancelled" {
		return nil, wrongState(EmailApproval, status, "edited")
	}
	// Empty text stays NULL where it was NULL, so saving without a change is no edit.
	if _, err := tx.ExecContext(ctx, `
		UPDATE email_campaigns SET name = $2, subject = $3,
			from_name = CASE WHEN COALESCE(from_name, '') = $4 THEN from_name ELSE $4 END,
			from_email = CASE WHEN COALESCE(from_email, '') = $5 THEN from_email ELSE $5 END,
			html_content = CASE WHEN COALESCE(html_content, '') = $6 THEN html_content ELSE $6 END,
			utm_source = NULLIF($7, ''), utm_medium = NULLIF($8, ''), utm_campaign = NULLIF($9, ''), utm_content = NULLIF($10, ''),
			planned_budget = $11, updated_at = NOW()
		WHERE id = $1
	`, id, in.Name, in.Subject, in.FromName, in.FromEmail, in.HTMLContent, in.UTMSource, in.UTMMedium, in.UTMCampaign, in.UTMContent, in.PlannedBudget); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM email_campaign_lists WHERE campaign_id = $1 AND NOT (list_id::text = ANY($2))`, id, pq.Array(append([]string{}, in.ListIDs...))); err != nil {
		return nil, err
	}
	if err := linkLists(ctx, tx, orgID, id, in.ListIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCampaign(ctx, orgID, id)
}

// approvalColumns reads the approval of the row "c".
const approvalColumns = `c.submitted_by, c.submitted_at, c.approved_by, COALESCE((SELECT u.full_name FROM users u WHERE u.id = c.approved_by), ''),
	c.approved_at, c.rejected_by, c.rejected_at, COALESCE(c.rejection_reason, '')`

func approvalFields(a *domain.CampaignApproval) []any {
	return []any{&a.SubmittedBy, &a.SubmittedAt, &a.ApprovedBy, &a.ApprovedByName, &a.ApprovedAt, &a.RejectedBy, &a.RejectedAt, &a.RejectionReason}
}

// GetCampaign returns one campaign with its content and lists.
func (s *EmailMarketingService) GetCampaign(ctx context.Context, orgID, id string) (*domain.EmailCampaign, error) {
	c := &domain.EmailCampaign{}
	fields := append([]any{&c.ID, &c.OrganizationID, &c.Name, &c.Subject, &c.FromName, &c.FromEmail, &c.HTMLContent, &c.Status,
		&c.UTMSource, &c.UTMMedium, &c.UTMCampaign, &c.UTMContent, &c.PlannedBudget, &c.TrackingEnabled, &c.CreatedAt, &c.UpdatedAt,
		pq.Array(&c.ListIDs)}, approvalFields(&c.CampaignApproval)...)
	err := s.db.QueryRowContext(ctx, `
		SELECT c.id, c.organization_id, c.name, c.subject, COALESCE(c.from_name, ''), COALESCE(c.from_email, ''), COALESCE(c.html_content, ''), c.status,
			COALESCE(c.utm_source, ''), COALESCE(c.utm_medium, ''), COALESCE(c.utm_campaign, ''), COALESCE(c.utm_content, ''), c.planned_budget,
			COALESCE(c.tracking_enabled, FALSE), c.created_at, c.updated_at,
			ARRAY(SELECT l.list_id::text FROM email_campaign_lists l WHERE l.campaign_id = c.id ORDER BY 1), `+approvalColumns+`
		FROM email_campaigns c WHERE c.id = $1 AND c.organization_id = $2
	`, id, orgID).Scan(fields...)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	return c, nil
}

// ===========================
// PLANNED SOCIAL POSTS
// ===========================

// StartTimer plans an approved post for its time. Without a time it waits for
// somebody to publish it.
func (s *SocialPublishService) StartTimer(ctx context.Context, orgID, postID string) {
	var at *time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT scheduled_at FROM social_publish_posts WHERE id = $1 AND organization_id = $2 AND status = 'approved'
	`, postID, orgID).Scan(&at)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("post %s has no timer; it is planned again at the next start: %v", postID, err)
	}
	if err != nil || at == nil || at.IsZero() {
		return
	}
	s.startTimerAt(orgID, postID, *at)
}

func (s *SocialPublishService) startTimerAt(orgID, postID string, at time.Time) {
	s.scheduler.SchedulePost(postID, at, func() {
		// PublishPost checks the approval again: it may be gone by then.
		_ = s.PublishPost(context.Background(), orgID, postID)
	})
}
