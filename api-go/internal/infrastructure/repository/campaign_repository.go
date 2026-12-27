package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/google/uuid"
)

// campaignRepository implements domain.CampaignRepository
type campaignRepository struct {
	db *sql.DB
}

// NewCampaignRepository creates a new campaign repository
func NewCampaignRepository(db *sql.DB) domain.CampaignRepository {
	return &campaignRepository{db: db}
}

// Create creates a new campaign
func (r *campaignRepository) Create(ctx context.Context, campaign *domain.Campaign) error {
	query := `
		INSERT INTO campaigns (id, organization_id, name, type, status, budget, spent, impressions, clicks, conversions, start_date, end_date, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`

	now := time.Now()
	campaign.CreatedAt = now
	campaign.UpdatedAt = now

	var endDate interface{}
	if campaign.EndDate != nil {
		endDate = *campaign.EndDate
	}

	_, err := r.db.ExecContext(ctx, query,
		campaign.ID,
		campaign.OrganizationID,
		campaign.Name,
		campaign.Type,
		campaign.Status,
		campaign.Budget,
		campaign.Spent,
		campaign.Impressions,
		campaign.Clicks,
		campaign.Conversions,
		campaign.StartDate,
		endDate,
		campaign.CreatedAt,
		campaign.UpdatedAt,
	)

	return err
}

// campaignColumns is the column list that scanCampaign reads, in its order.
const campaignColumns = "id, organization_id, name, type, status, budget, spent, impressions, clicks, conversions, " +
	"start_date, end_date, created_at, updated_at"

const selectCampaign = "SELECT " + campaignColumns + " FROM campaigns "

// scanCampaign reads one row of campaignColumns.
func scanCampaign(row rowScanner) (*domain.Campaign, error) {
	campaign := &domain.Campaign{}
	var endDate sql.NullTime

	err := row.Scan(
		&campaign.ID,
		&campaign.OrganizationID,
		&campaign.Name,
		&campaign.Type,
		&campaign.Status,
		&campaign.Budget,
		&campaign.Spent,
		&campaign.Impressions,
		&campaign.Clicks,
		&campaign.Conversions,
		&campaign.StartDate,
		&endDate,
		&campaign.CreatedAt,
		&campaign.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if endDate.Valid {
		campaign.EndDate = &endDate.Time
	}

	return campaign, nil
}

// GetByID retrieves a campaign by ID
func (r *campaignRepository) GetByID(ctx context.Context, organizationID, id string) (*domain.Campaign, error) {
	campaign, err := scanCampaign(r.db.QueryRowContext(ctx, selectCampaign+`WHERE id = $1 AND organization_id = $2`, id, organizationID))
	if err != nil {
		return nil, tenant.NotFound(err)
	}

	return campaign, nil
}

// GetAllByOrganizationID retrieves all campaigns for an organization with pagination
func (r *campaignRepository) GetAllByOrganizationID(ctx context.Context, organizationID string, limit, offset int) ([]*domain.Campaign, error) {
	query := selectCampaign + `
		WHERE organization_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	return queryRows(ctx, r.db, scanCampaign, query, organizationID, limit, offset)
}

// Update updates an existing campaign
func (r *campaignRepository) Update(ctx context.Context, campaign *domain.Campaign) error {
	query := `
		UPDATE campaigns
		SET name = $2, type = $3, status = $4, budget = $5, spent = $6,
		    impressions = $7, clicks = $8, conversions = $9, start_date = $10,
		    end_date = $11, updated_at = $12
		WHERE id = $1 AND organization_id = $13
	`

	campaign.UpdatedAt = time.Now()

	var endDate interface{}
	if campaign.EndDate != nil {
		endDate = *campaign.EndDate
	}

	result, err := r.db.ExecContext(ctx, query,
		campaign.ID,
		campaign.Name,
		campaign.Type,
		campaign.Status,
		campaign.Budget,
		campaign.Spent,
		campaign.Impressions,
		campaign.Clicks,
		campaign.Conversions,
		campaign.StartDate,
		endDate,
		campaign.UpdatedAt,
		campaign.OrganizationID,
	)

	return tenant.Affected(result, err)
}

// Delete deletes a campaign
func (r *campaignRepository) Delete(ctx context.Context, organizationID, id string) error {
	query := `DELETE FROM campaigns WHERE id = $1 AND organization_id = $2`
	return tenant.Affected(r.db.ExecContext(ctx, query, id, organizationID))
}

// GetByStatus retrieves campaigns by status for an organization
func (r *campaignRepository) GetByStatus(ctx context.Context, organizationID, status string, limit, offset int) ([]*domain.Campaign, error) {
	query := selectCampaign + `
		WHERE organization_id = $1 AND status = $2
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`

	return queryRows(ctx, r.db, scanCampaign, query, organizationID, status, limit, offset)
}

// GetByType retrieves campaigns by type for an organization
func (r *campaignRepository) GetByType(ctx context.Context, organizationID, campaignType string, limit, offset int) ([]*domain.Campaign, error) {
	query := selectCampaign + `
		WHERE organization_id = $1 AND type = $2
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`

	return queryRows(ctx, r.db, scanCampaign, query, organizationID, campaignType, limit, offset)
}

// Helper function to generate UUID
func generateUUID() string {
	return uuid.New().String()
}
