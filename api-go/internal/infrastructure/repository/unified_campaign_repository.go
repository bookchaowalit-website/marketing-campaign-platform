package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/google/uuid"
)

type unifiedCampaignRepository struct {
	db *sql.DB
}

// NewUnifiedCampaignRepository creates a new repository
func NewUnifiedCampaignRepository(db *sql.DB) domain.UnifiedCampaignRepository {
	return &unifiedCampaignRepository{db: db}
}

func (r *unifiedCampaignRepository) Create(c *domain.UnifiedCampaign) error {
	query := `
		INSERT INTO unified_campaignes (id, organization_id, group_id, name, description,
			channel_category, channel, budget, spent, target_audience, status,
			start_date, end_date, timezone, owner_id, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
	`
	now := time.Now()
	c.ID = uuid.New().String()
	c.CreatedAt = now
	c.UpdatedAt = now

	if c.GroupID != nil {
		if err := tenant.RequireOwned(context.Background(), r.db, tenant.CampaignGroups, c.OrganizationID, *c.GroupID); err != nil {
			return err
		}
	}

	_, err := r.db.Exec(query, c.ID, c.OrganizationID, c.GroupID, c.Name, c.Description,
		c.ChannelCategory, c.Channel, c.Budget, c.Spent, c.TargetAudience, c.Status,
		c.StartDate, c.EndDate, c.Timezone, c.OwnerID, c.CreatedBy, c.CreatedAt, c.UpdatedAt)
	return err
}

func (r *unifiedCampaignRepository) GetByID(organizationID, id string) (*domain.UnifiedCampaign, error) {
	query := `
		SELECT id, organization_id, group_id, name, COALESCE(description, ''), channel_category, channel,
			budget, spent, COALESCE(cost_per_acquisition, 0), COALESCE(return_on_ad_spend, 0), COALESCE(target_audience, ''), status, start_date, end_date,
			timezone, COALESCE(utm_source, ''), COALESCE(utm_medium, ''), COALESCE(utm_campaign, ''),
			COALESCE(tracking_url, ''), COALESCE(creative_brief, ''),
			approval_status, approved_by, approved_at, COALESCE(rejection_reason, ''),
			impressions, clicks, conversions, revenue, leads,
			COALESCE(owner_id::text, ''), COALESCE(created_by::text, ''), created_at, updated_at
		FROM unified_campaignes WHERE id = $1 AND organization_id = $2
	`
	c := &domain.UnifiedCampaign{}
	err := r.db.QueryRow(query, id, organizationID).Scan(
		&c.ID, &c.OrganizationID, &c.GroupID, &c.Name, &c.Description,
		&c.ChannelCategory, &c.Channel, &c.Budget, &c.Spent, &c.CPA, &c.ROAS,
		&c.TargetAudience, &c.Status, &c.StartDate, &c.EndDate, &c.Timezone,
		&c.UTMSource, &c.UTMMedium, &c.UTMCampaign, &c.TrackingURL, &c.CreativeBrief,
		&c.ApprovalStatus, &c.ApprovedBy, &c.ApprovedAt, &c.RejectionReason,
		&c.Impressions, &c.Clicks, &c.Conversions, &c.Revenue, &c.Leads,
		&c.OwnerID, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	return c, nil
}

func (r *unifiedCampaignRepository) List(orgID, channel, status string, limit, offset int) ([]*domain.UnifiedCampaign, int, error) {
	var total int
	if err := r.db.QueryRow(`
		SELECT COUNT(*) FROM unified_campaignes
		WHERE organization_id = $1 AND ($2 = '' OR channel = $2) AND ($3 = '' OR status = $3)
	`, orgID, channel, status).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(`
		SELECT id, organization_id, group_id, name, COALESCE(description, ''), channel_category, channel,
			budget, spent, COALESCE(cost_per_acquisition, 0), COALESCE(return_on_ad_spend, 0), COALESCE(target_audience, ''), status, start_date, end_date,
			timezone, COALESCE(utm_source, ''), COALESCE(owner_id::text, ''), COALESCE(created_by::text, ''), created_at, updated_at
		FROM unified_campaignes
		WHERE organization_id = $1 AND ($2 = '' OR channel = $2) AND ($3 = '' OR status = $3)
		ORDER BY created_at DESC LIMIT $4 OFFSET $5
	`, orgID, channel, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var campaigns []*domain.UnifiedCampaign
	for rows.Next() {
		c := &domain.UnifiedCampaign{}
		err := rows.Scan(
			&c.ID, &c.OrganizationID, &c.GroupID, &c.Name, &c.Description,
			&c.ChannelCategory, &c.Channel, &c.Budget, &c.Spent, &c.CPA, &c.ROAS,
			&c.TargetAudience, &c.Status, &c.StartDate, &c.EndDate, &c.Timezone,
			&c.UTMSource, &c.OwnerID, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
		if err != nil {
			return nil, 0, err
		}
		campaigns = append(campaigns, c)
	}
	return campaigns, total, nil
}

// unifiedEdited is true when an update changes what was approved.
const unifiedEdited = `(approval_status = 'approved' AND (COALESCE(description, ''), COALESCE(budget, 0), COALESCE(target_audience, ''), COALESCE(tracking_url, ''), COALESCE(creative_brief, ''))
	IS DISTINCT FROM (COALESCE($2::text, ''), COALESCE($3::numeric(15,2), 0), COALESCE($5::text, ''), COALESCE($9::varchar, ''), COALESCE($10::text, '')))`

func (r *unifiedCampaignRepository) Update(c *domain.UnifiedCampaign) error {
	query := `
		UPDATE unified_campaignes SET name=$1, description=$2, budget=$3, spent=$4,
			target_audience=$5, status=$6, start_date=$7, end_date=$8, tracking_url=$9,
			creative_brief=$10, updated_at=$11,
			approval_status = CASE WHEN `+unifiedEdited+` THEN 'pending' ELSE approval_status END,
			approved_by = CASE WHEN `+unifiedEdited+` THEN NULL ELSE approved_by END,
			approved_at = CASE WHEN `+unifiedEdited+` THEN NULL ELSE approved_at END
		WHERE id=$12 AND organization_id=$13
	`
	c.UpdatedAt = time.Now()
	result, err := r.db.Exec(query, c.Name, c.Description, c.Budget, c.Spent,
		c.TargetAudience, c.Status, c.StartDate, c.EndDate, c.TrackingURL,
		c.CreativeBrief, c.UpdatedAt, c.ID, c.OrganizationID)
	return tenant.Affected(result, err)
}

func (r *unifiedCampaignRepository) Delete(organizationID, id string) error {
	return tenant.Affected(r.db.Exec(`DELETE FROM unified_campaignes WHERE id = $1 AND organization_id = $2`, id, organizationID))
}

func (r *unifiedCampaignRepository) SubmitForApproval(organizationID, id string) error {
	return tenant.Affected(r.db.Exec(`UPDATE unified_campaignes SET approval_status='pending', updated_at=NOW() WHERE id=$1 AND organization_id=$2`, id, organizationID))
}

func (r *unifiedCampaignRepository) Approve(organizationID, id, approverID string) error {
	now := time.Now()
	return tenant.Affected(r.db.Exec(`UPDATE unified_campaignes SET approval_status='approved', approved_by=$1, approved_at=$2, updated_at=NOW() WHERE id=$3 AND organization_id=$4`, approverID, now, id, organizationID))
}

func (r *unifiedCampaignRepository) Reject(organizationID, id, reason string) error {
	return tenant.Affected(r.db.Exec(`UPDATE unified_campaignes SET approval_status='rejected', rejection_reason=$1, updated_at=NOW() WHERE id=$2 AND organization_id=$3`, reason, id, organizationID))
}

func itoa(i int) string {
	return string(rune('0' + i))
}
