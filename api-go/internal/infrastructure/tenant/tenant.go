// Package tenant holds the few database helpers that every organization-scoped
// query shares.
package tenant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/lib/pq"
)

// invalidTextRepresentation is what PostgreSQL returns for a malformed UUID.
const invalidTextRepresentation = "22P02"

// NotFound turns "no such row" into domain.ErrNotFound and leaves every other
// error as it is. A malformed ID cannot match a row either.
func NotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == invalidTextRepresentation {
		return domain.ErrNotFound
	}
	return err
}

// Affected checks a scoped UPDATE or DELETE: when it touched no row, the row is
// missing or belongs to another organization.
func Affected(result sql.Result, err error) error {
	if err != nil {
		return NotFound(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Table is a table whose rows a request may refer to by ID.
type Table struct {
	name               string
	organizationColumn string
}

// Tables that other rows refer to.
var (
	Campaigns        = Table{"campaigns", "organization_id"}
	UnifiedCampaigns = Table{"unified_campaignes", "organization_id"}
	CampaignGroups   = Table{"campaign_groups", "organization_id"}
	BudgetPeriods    = Table{"budget_periods", "organization_id"}
	EmailLists       = Table{"email_lists", "organization_id"}
	EmailCampaigns   = Table{"email_campaigns", "organization_id"}
	EmailTemplates   = Table{"email_templates", "organization_id"}
	SocialPosts      = Table{"social_posts", "organization_id"}
	SocialAccounts   = Table{"social_accounts", "organization_id"}
	LandingPages     = Table{"landing_pages", "organization_id"}
	AdPlatforms      = Table{"ad_platforms", "org_id"}
	SMSLists         = Table{"sms_lists", "org_id"}
	SMSCampaigns     = Table{"sms_campaigns", "org_id"}
)

// Queryer is implemented by *sql.DB and *sql.Tx.
type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// RequireOwned checks that a row named by the client belongs to the
// organization. Without it a request could attach its own row to another
// organization's campaign, list or account.
func RequireOwned(ctx context.Context, db Queryer, table Table, organizationID, id string) error {
	query := fmt.Sprintf("SELECT 1 FROM %s WHERE id = $1 AND %s = $2", table.name, table.organizationColumn)
	var one int
	return NotFound(db.QueryRowContext(ctx, query, id, organizationID).Scan(&one))
}
