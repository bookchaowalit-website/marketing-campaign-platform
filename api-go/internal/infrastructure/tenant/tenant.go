// Package tenant holds the few database helpers that every organization-scoped
// query shares.
package tenant

import (
	"context"
	"database/sql"
	"errors"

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

// Table is a table whose rows a request may refer to by ID, written as the
// query that finds a row ($1) of an organization ($2).
type Table string

// Tables that other rows refer to.
const (
	Campaigns        Table = "SELECT 1 FROM campaigns WHERE id = $1 AND organization_id = $2"
	UnifiedCampaigns Table = "SELECT 1 FROM unified_campaignes WHERE id = $1 AND organization_id = $2"
	CampaignGroups   Table = "SELECT 1 FROM campaign_groups WHERE id = $1 AND organization_id = $2"
	BudgetPeriods    Table = "SELECT 1 FROM budget_periods WHERE id = $1 AND organization_id = $2"
	EmailLists       Table = "SELECT 1 FROM email_lists WHERE id = $1 AND organization_id = $2"
	EmailCampaigns   Table = "SELECT 1 FROM email_campaigns WHERE id = $1 AND organization_id = $2"
	EmailSubscribers Table = "SELECT 1 FROM email_subscribers WHERE id = $1 AND organization_id = $2"
	EmailTemplates   Table = "SELECT 1 FROM email_templates WHERE id = $1 AND organization_id = $2"
	SocialPosts      Table = "SELECT 1 FROM social_posts WHERE id = $1 AND organization_id = $2"
	SocialAccounts   Table = "SELECT 1 FROM social_accounts WHERE id = $1 AND organization_id = $2"
	LandingPages     Table = "SELECT 1 FROM landing_pages WHERE id = $1 AND organization_id = $2"
	AdPlatforms      Table = "SELECT 1 FROM ad_platforms WHERE id = $1 AND org_id = $2"
	SMSLists         Table = "SELECT 1 FROM sms_lists WHERE id = $1 AND org_id = $2"
	SMSCampaigns     Table = "SELECT 1 FROM sms_campaigns WHERE id = $1 AND org_id = $2"
)

// Queryer is implemented by *sql.DB and *sql.Tx.
type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// RequireOwned checks that a row named by the client belongs to the
// organization. Without it a request could attach its own row to another
// organization's campaign, list or account.
func RequireOwned(ctx context.Context, db Queryer, table Table, organizationID, id string) error {
	var one int
	return NotFound(db.QueryRowContext(ctx, string(table), id, organizationID).Scan(&one))
}
