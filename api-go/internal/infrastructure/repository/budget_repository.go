package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/lib/pq"
)

type budgetPeriodRepository struct {
	db *sql.DB
}

func NewBudgetPeriodRepository(db *sql.DB) domain.BudgetPeriodRepository {
	return &budgetPeriodRepository{db: db}
}

func (r *budgetPeriodRepository) Create(ctx context.Context, period *domain.BudgetPeriod) error {
	query := `
		INSERT INTO budget_periods (id, organization_id, name, period_type, start_date, end_date, total_budget, total_allocated, total_spent, status, notes, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`
	now := time.Now()
	period.CreatedAt = now
	period.UpdatedAt = now

	var createdBy interface{}
	if period.CreatedBy != nil {
		createdBy = *period.CreatedBy
	}

	_, err := r.db.ExecContext(ctx, query,
		period.ID,
		period.OrganizationID,
		period.Name,
		period.PeriodType,
		period.StartDate,
		period.EndDate,
		period.TotalBudget,
		period.TotalAllocated,
		period.TotalSpent,
		period.Status,
		period.Notes,
		createdBy,
		period.CreatedAt,
		period.UpdatedAt,
	)
	return err
}

// periodColumns reads the period "p". The totals are added up from the stored
// rows each time. A spend counts for the period of its allocation, and without
// one for every period that holds its day.
const periodColumns = `id, organization_id, name, period_type, start_date, end_date, total_budget,
	COALESCE((SELECT SUM(a.allocated_amount) FROM budget_allocations a WHERE a.period_id = p.id), 0),
	COALESCE((SELECT SUM(t.amount) FROM budget_transactions t WHERE t.organization_id = p.organization_id AND (
		t.allocation_id IN (SELECT a.id FROM budget_allocations a WHERE a.period_id = p.id)
		OR (t.allocation_id IS NULL AND t.transaction_date::date BETWEEN p.start_date AND p.end_date))), 0),
	status, COALESCE(notes, ''), created_by, created_at, updated_at,
	COALESCE((SELECT t.currency FROM budget_transactions t WHERE t.organization_id = p.organization_id LIMIT 1), 'USD')`

func (r *budgetPeriodRepository) GetByID(ctx context.Context, organizationID, id string) (*domain.BudgetPeriod, error) {
	query := `
		SELECT ` + periodColumns + `
		FROM budget_periods p
		WHERE id = $1 AND organization_id = $2
	`
	period := &domain.BudgetPeriod{}
	var createdBy sql.NullString

	err := r.db.QueryRowContext(ctx, query, id, organizationID).Scan(
		&period.ID,
		&period.OrganizationID,
		&period.Name,
		&period.PeriodType,
		&period.StartDate,
		&period.EndDate,
		&period.TotalBudget,
		&period.TotalAllocated,
		&period.TotalSpent,
		&period.Status,
		&period.Notes,
		&createdBy,
		&period.CreatedAt,
		&period.UpdatedAt,
		&period.Currency,
	)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	if createdBy.Valid {
		period.CreatedBy = &createdBy.String
	}
	return period, nil
}

func (r *budgetPeriodRepository) List(ctx context.Context, organizationID string, limit, offset int) ([]*domain.BudgetPeriod, error) {
	query := `
		SELECT ` + periodColumns + `
		FROM budget_periods p
		WHERE organization_id = $1
		ORDER BY start_date DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.QueryContext(ctx, query, organizationID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	periods := make([]*domain.BudgetPeriod, 0)
	for rows.Next() {
		period := &domain.BudgetPeriod{}
		var createdBy sql.NullString

		err := rows.Scan(
			&period.ID,
			&period.OrganizationID,
			&period.Name,
			&period.PeriodType,
			&period.StartDate,
			&period.EndDate,
			&period.TotalBudget,
			&period.TotalAllocated,
			&period.TotalSpent,
			&period.Status,
			&period.Notes,
			&createdBy,
			&period.CreatedAt,
			&period.UpdatedAt,
			&period.Currency,
		)
		if err != nil {
			return nil, err
		}
		if createdBy.Valid {
			period.CreatedBy = &createdBy.String
		}
		periods = append(periods, period)
	}
	return periods, rows.Err()
}

func (r *budgetPeriodRepository) Update(ctx context.Context, period *domain.BudgetPeriod) error {
	query := `
		UPDATE budget_periods
		SET name = $2, period_type = $3, start_date = $4, end_date = $5, total_budget = $6,
		    status = $7, notes = $8, updated_at = $9
		WHERE id = $1 AND organization_id = $10
	`
	period.UpdatedAt = time.Now()

	result, err := r.db.ExecContext(ctx, query,
		period.ID,
		period.Name,
		period.PeriodType,
		period.StartDate,
		period.EndDate,
		period.TotalBudget,
		period.Status,
		period.Notes,
		period.UpdatedAt,
		period.OrganizationID,
	)
	return tenant.Affected(result, err)
}

func (r *budgetPeriodRepository) Delete(ctx context.Context, organizationID, id string) error {
	return tenant.Affected(r.db.ExecContext(ctx, `DELETE FROM budget_periods WHERE id = $1 AND organization_id = $2`, id, organizationID))
}

// ===========================
// Budget Allocation Repository
// ===========================

// allocationColumns reads an allocation. Its spend is added up from the stored
// rows, so two spends at the same time cannot lose one.
const allocationColumns = `id, period_id, channel, channel_category, allocated_amount,
	COALESCE((SELECT SUM(t.amount) FROM budget_transactions t WHERE t.allocation_id = budget_allocations.id), 0),
	forecast_amount, COALESCE(notes, ''), created_at, updated_at`

type budgetAllocationRepository struct {
	db *sql.DB
}

func NewBudgetAllocationRepository(db *sql.DB) domain.BudgetAllocationRepository {
	return &budgetAllocationRepository{db: db}
}

func (r *budgetAllocationRepository) Create(ctx context.Context, organizationID string, alloc *domain.BudgetAllocation) error {
	if err := tenant.RequireOwned(ctx, r.db, tenant.BudgetPeriods, organizationID, alloc.PeriodID); err != nil {
		return err
	}

	query := `
		INSERT INTO budget_allocations (id, period_id, channel, channel_category, allocated_amount, spent_amount, forecast_amount, notes, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	now := time.Now()
	alloc.CreatedAt = now
	alloc.UpdatedAt = now

	var forecastAmt interface{}
	if alloc.ForecastAmount != nil {
		forecastAmt = *alloc.ForecastAmount
	}

	_, err := r.db.ExecContext(ctx, query,
		alloc.ID,
		alloc.PeriodID,
		alloc.Channel,
		alloc.ChannelCategory,
		alloc.AllocatedAmount,
		alloc.SpentAmount,
		forecastAmt,
		alloc.Notes,
		alloc.CreatedAt,
		alloc.UpdatedAt,
	)
	return err
}

func (r *budgetAllocationRepository) GetByPeriod(ctx context.Context, organizationID, periodID string) ([]*domain.BudgetAllocation, error) {
	query := `
		SELECT ` + allocationColumns + `
		FROM budget_allocations
		WHERE period_id = $1 AND period_id IN (SELECT id FROM budget_periods WHERE organization_id = $2)
		ORDER BY channel
	`
	rows, err := r.db.QueryContext(ctx, query, periodID, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	allocs := make([]*domain.BudgetAllocation, 0)
	for rows.Next() {
		a := &domain.BudgetAllocation{}
		var forecastAmt sql.NullFloat64

		err := rows.Scan(
			&a.ID,
			&a.PeriodID,
			&a.Channel,
			&a.ChannelCategory,
			&a.AllocatedAmount,
			&a.SpentAmount,
			&forecastAmt,
			&a.Notes,
			&a.CreatedAt,
			&a.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		if forecastAmt.Valid {
			a.ForecastAmount = &forecastAmt.Float64
		}
		allocs = append(allocs, a)
	}
	return allocs, rows.Err()
}

func (r *budgetAllocationRepository) GetByID(ctx context.Context, organizationID, id string) (*domain.BudgetAllocation, error) {
	query := `
		SELECT ` + allocationColumns + `
		FROM budget_allocations
		WHERE id = $1 AND period_id IN (SELECT id FROM budget_periods WHERE organization_id = $2)
	`
	a := &domain.BudgetAllocation{}
	var forecastAmt sql.NullFloat64

	err := r.db.QueryRowContext(ctx, query, id, organizationID).Scan(
		&a.ID,
		&a.PeriodID,
		&a.Channel,
		&a.ChannelCategory,
		&a.AllocatedAmount,
		&a.SpentAmount,
		&forecastAmt,
		&a.Notes,
		&a.CreatedAt,
		&a.UpdatedAt,
	)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	if forecastAmt.Valid {
		a.ForecastAmount = &forecastAmt.Float64
	}
	return a, nil
}

func (r *budgetAllocationRepository) Update(ctx context.Context, organizationID string, alloc *domain.BudgetAllocation) error {
	query := `
		UPDATE budget_allocations
		SET channel = $2, channel_category = $3, allocated_amount = $4,
		    forecast_amount = $5, notes = $6, updated_at = $7
		WHERE id = $1 AND period_id IN (SELECT id FROM budget_periods WHERE organization_id = $8)
	`
	alloc.UpdatedAt = time.Now()

	var forecastAmt interface{}
	if alloc.ForecastAmount != nil {
		forecastAmt = *alloc.ForecastAmount
	}

	result, err := r.db.ExecContext(ctx, query,
		alloc.ID,
		alloc.Channel,
		alloc.ChannelCategory,
		alloc.AllocatedAmount,
		forecastAmt,
		alloc.Notes,
		alloc.UpdatedAt,
		organizationID,
	)
	return tenant.Affected(result, err)
}

func (r *budgetAllocationRepository) Delete(ctx context.Context, organizationID, id string) error {
	return tenant.Affected(r.db.ExecContext(ctx, `DELETE FROM budget_allocations WHERE id = $1 AND period_id IN (SELECT id FROM budget_periods WHERE organization_id = $2)`, id, organizationID))
}

// ===========================
// Budget Transaction Repository
// ===========================

type budgetTransactionRepository struct {
	db *sql.DB
}

func NewBudgetTransactionRepository(db *sql.DB) domain.BudgetTransactionRepository {
	return &budgetTransactionRepository{db: db}
}

func (r *budgetTransactionRepository) Create(ctx context.Context, txn *domain.BudgetTransaction) error {
	query := `
		INSERT INTO budget_transactions (id, organization_id, campaign_id, allocation_id, channel, amount, currency, transaction_date, description, invoice_number, vendor, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`
	now := time.Now()
	txn.CreatedAt = now

	var campaignID, allocationID, invoiceNumber, vendor interface{}
	if txn.CampaignID != nil {
		if err := tenant.RequireOwned(ctx, r.db, tenant.UnifiedCampaigns, txn.OrganizationID, *txn.CampaignID); err != nil {
			return err
		}
		campaignID = *txn.CampaignID
	}
	if txn.AllocationID != nil {
		allocationID = *txn.AllocationID
	}
	if txn.InvoiceNumber != nil {
		invoiceNumber = *txn.InvoiceNumber
	}
	if txn.Vendor != nil {
		vendor = *txn.Vendor
	}

	// An organization works in one currency, or the totals would add unlike money.
	// The lock makes two first spends wait for each other.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, txn.OrganizationID); err != nil {
		return err
	}
	var used string
	err = tx.QueryRowContext(ctx, `SELECT currency FROM budget_transactions WHERE organization_id = $1 LIMIT 1`, txn.OrganizationID).Scan(&used)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	switch {
	case txn.Currency == "" && used != "":
		txn.Currency = used
	case txn.Currency == "":
		txn.Currency = "USD"
	case used != "" && used != txn.Currency:
		return fmt.Errorf("%w: %s", domain.ErrOtherCurrency, used)
	}

	if _, err := tx.ExecContext(ctx, query,
		txn.ID,
		txn.OrganizationID,
		campaignID,
		allocationID,
		txn.Channel,
		txn.Amount,
		txn.Currency,
		txn.TransactionDate,
		txn.Description,
		invoiceNumber,
		vendor,
		txn.CreatedAt,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *budgetTransactionRepository) List(ctx context.Context, organizationID string, limit, offset int) ([]*domain.BudgetTransaction, error) {
	query := `
		SELECT id, organization_id, campaign_id, allocation_id, channel, amount, currency, transaction_date, COALESCE(description, ''), invoice_number, vendor, created_at
		FROM budget_transactions
		WHERE organization_id = $1
		ORDER BY transaction_date DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.QueryContext(ctx, query, organizationID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	txns := make([]*domain.BudgetTransaction, 0)
	for rows.Next() {
		t := &domain.BudgetTransaction{}
		var campaignID, allocationID, invoiceNumber, vendor sql.NullString

		err := rows.Scan(
			&t.ID,
			&t.OrganizationID,
			&campaignID,
			&allocationID,
			&t.Channel,
			&t.Amount,
			&t.Currency,
			&t.TransactionDate,
			&t.Description,
			&invoiceNumber,
			&vendor,
			&t.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		if campaignID.Valid {
			t.CampaignID = &campaignID.String
		}
		if allocationID.Valid {
			t.AllocationID = &allocationID.String
		}
		if invoiceNumber.Valid {
			t.InvoiceNumber = &invoiceNumber.String
		}
		if vendor.Valid {
			t.Vendor = &vendor.String
		}
		txns = append(txns, t)
	}
	return txns, rows.Err()
}

// ===========================
// Budget Alert Repository
// ===========================

type budgetAlertRepository struct {
	db *sql.DB
}

func NewBudgetAlertRepository(db *sql.DB) domain.BudgetAlertRepository {
	return &budgetAlertRepository{db: db}
}

func (r *budgetAlertRepository) Create(ctx context.Context, alert *domain.BudgetAlert) error {
	if err := tenant.RequireOwned(ctx, r.db, tenant.BudgetPeriods, alert.OrganizationID, alert.PeriodID); err != nil {
		return err
	}

	query := `
		INSERT INTO budget_alerts (id, organization_id, period_id, campaign_id, alert_type, threshold_percent, triggered, triggered_at, notified_users, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	now := time.Now()
	alert.CreatedAt = now

	var campaignID, triggeredAt interface{}
	if alert.CampaignID != nil {
		if err := tenant.RequireOwned(ctx, r.db, tenant.UnifiedCampaigns, alert.OrganizationID, *alert.CampaignID); err != nil {
			return err
		}
		campaignID = *alert.CampaignID
	}
	if alert.TriggeredAt != nil {
		triggeredAt = *alert.TriggeredAt
	}

	_, err := r.db.ExecContext(ctx, query,
		alert.ID,
		alert.OrganizationID,
		alert.PeriodID,
		campaignID,
		alert.AlertType,
		alert.ThresholdPercent,
		alert.Triggered,
		triggeredAt,
		pq.Array(alert.NotifiedUsers),
		alert.CreatedAt,
	)
	return err
}

func (r *budgetAlertRepository) List(ctx context.Context, organizationID string, limit, offset int) ([]*domain.BudgetAlert, error) {
	query := `
		SELECT id, organization_id, period_id, campaign_id, alert_type, threshold_percent, triggered, triggered_at, notified_users, created_at
		FROM budget_alerts
		WHERE organization_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.QueryContext(ctx, query, organizationID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	alerts := make([]*domain.BudgetAlert, 0)
	for rows.Next() {
		a := &domain.BudgetAlert{}
		var campaignID sql.NullString
		var triggeredAt sql.NullTime
		var notifiedUsers []string

		err := rows.Scan(
			&a.ID,
			&a.OrganizationID,
			&a.PeriodID,
			&campaignID,
			&a.AlertType,
			&a.ThresholdPercent,
			&a.Triggered,
			&triggeredAt,
			pq.Array(&notifiedUsers),
			&a.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		if campaignID.Valid {
			a.CampaignID = &campaignID.String
		}
		if triggeredAt.Valid {
			a.TriggeredAt = &triggeredAt.Time
		}
		if notifiedUsers != nil {
			a.NotifiedUsers = notifiedUsers
		}
		alerts = append(alerts, a)
	}
	return alerts, rows.Err()
}

func (r *budgetAlertRepository) MarkTriggered(ctx context.Context, organizationID, id string, triggeredAt time.Time) error {
	query := `UPDATE budget_alerts SET triggered = true, triggered_at = $2 WHERE id = $1 AND organization_id = $3`
	return tenant.Affected(r.db.ExecContext(ctx, query, id, triggeredAt, organizationID))
}
