package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// externalAffiliateOrderRepository implements domain.ExternalAffiliateOrderRepository
type externalAffiliateOrderRepository struct {
	db *sql.DB
}

// NewExternalAffiliateOrderRepository creates a new external affiliate order repository
func NewExternalAffiliateOrderRepository(db *sql.DB) domain.ExternalAffiliateOrderRepository {
	return &externalAffiliateOrderRepository{db: db}
}

// Create creates a new order
func (r *externalAffiliateOrderRepository) Create(ctx context.Context, order *domain.ExternalAffiliateOrder) error {
	query := `
		INSERT INTO external_affiliate_orders (
			id, account_id, product_id, platform, order_id, parent_order_id, order_status, order_date,
			order_items, order_amount, product_amount, shipping_amount, discount_amount, currency,
			commission_rate, commission_amount, commission_status, customer_id, traffic_source,
			utm_source, utm_medium, utm_campaign, synced_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)
	`

	now := time.Now()
	order.CreatedAt = now
	order.UpdatedAt = now
	order.SyncedAt = now

	var orderDate interface{}
	if order.OrderDate != nil {
		orderDate = *order.OrderDate
	}

	_, err := r.db.ExecContext(ctx, query,
		order.ID, order.AccountID, order.ProductID, order.Platform, order.OrderID, order.ParentOrderID,
		order.OrderStatus, orderDate, order.OrderItems, order.OrderAmount, order.ProductAmount,
		order.ShippingAmount, order.DiscountAmount, order.Currency, order.CommissionRate,
		order.CommissionAmount, order.CommissionStatus, order.CustomerID, order.TrafficSource,
		order.UTMSource, order.UTMMedium, order.UTMCampaign, order.SyncedAt, order.CreatedAt, order.UpdatedAt,
	)

	return err
}

// externalOrderColumns is the column list that scanExternalOrder reads, in its order.
const externalOrderColumns = "id, account_id, product_id, platform, order_id, parent_order_id, order_status, order_date, " +
	"order_items, order_amount, product_amount, shipping_amount, discount_amount, currency, " +
	"commission_rate, commission_amount, commission_status, commission_paid_at, customer_id, " +
	"traffic_source, utm_source, utm_medium, utm_campaign, synced_at, created_at, updated_at"

// externalOrderListColumns is what scanExternalOrderSummary reads: the same order
// without commission_paid_at.
const externalOrderListColumns = "id, account_id, product_id, platform, order_id, parent_order_id, order_status, order_date, " +
	"order_items, order_amount, product_amount, shipping_amount, discount_amount, currency, " +
	"commission_rate, commission_amount, commission_status, customer_id, " +
	"traffic_source, utm_source, utm_medium, utm_campaign, synced_at, created_at, updated_at"

// scanExternalOrder reads one row of externalOrderColumns.
func scanExternalOrder(row rowScanner) (*domain.ExternalAffiliateOrder, error) {
	order := &domain.ExternalAffiliateOrder{}
	var orderDate, commissionPaidAt sql.NullTime
	var parentOrderID, productID, customerID, trafficSource, utmSource, utmMedium, utmCampaign sql.NullString

	err := row.Scan(
		&order.ID, &order.AccountID, &productID, &order.Platform, &order.OrderID, &parentOrderID,
		&order.OrderStatus, &orderDate, &order.OrderItems, &order.OrderAmount, &order.ProductAmount,
		&order.ShippingAmount, &order.DiscountAmount, &order.Currency, &order.CommissionRate,
		&order.CommissionAmount, &order.CommissionStatus, &commissionPaidAt, &customerID,
		&trafficSource, &utmSource, &utmMedium, &utmCampaign, &order.SyncedAt, &order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if commissionPaidAt.Valid {
		order.CommissionPaidAt = &commissionPaidAt.Time
	}
	setOrderNullables(order, orderDate, parentOrderID, productID, customerID, trafficSource, utmSource, utmMedium, utmCampaign)

	return order, nil
}

// scanExternalOrderSummary reads one row of externalOrderListColumns.
func scanExternalOrderSummary(row rowScanner) (*domain.ExternalAffiliateOrder, error) {
	order := &domain.ExternalAffiliateOrder{}
	var orderDate sql.NullTime
	var parentOrderID, productID, customerID, trafficSource, utmSource, utmMedium, utmCampaign sql.NullString

	err := row.Scan(
		&order.ID, &order.AccountID, &productID, &order.Platform, &order.OrderID, &parentOrderID,
		&order.OrderStatus, &orderDate, &order.OrderItems, &order.OrderAmount, &order.ProductAmount,
		&order.ShippingAmount, &order.DiscountAmount, &order.Currency, &order.CommissionRate,
		&order.CommissionAmount, &order.CommissionStatus, &customerID,
		&trafficSource, &utmSource, &utmMedium, &utmCampaign, &order.SyncedAt, &order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	setOrderNullables(order, orderDate, parentOrderID, productID, customerID, trafficSource, utmSource, utmMedium, utmCampaign)

	return order, nil
}

// setOrderNullables copies the columns that may be NULL into the order.
func setOrderNullables(order *domain.ExternalAffiliateOrder, orderDate sql.NullTime, parentOrderID, productID, customerID, trafficSource, utmSource, utmMedium, utmCampaign sql.NullString) {
	if orderDate.Valid {
		order.OrderDate = &orderDate.Time
	}
	if parentOrderID.Valid {
		order.ParentOrderID = parentOrderID.String
	}
	if productID.Valid {
		order.ProductID = productID.String
	}
	if customerID.Valid {
		order.CustomerID = customerID.String
	}
	if trafficSource.Valid {
		order.TrafficSource = trafficSource.String
	}
	if utmSource.Valid {
		order.UTMSource = utmSource.String
	}
	if utmMedium.Valid {
		order.UTMMedium = utmMedium.String
	}
	if utmCampaign.Valid {
		order.UTMCampaign = utmCampaign.String
	}
}

// GetByID retrieves an order by ID
func (r *externalAffiliateOrderRepository) GetByID(ctx context.Context, id string) (*domain.ExternalAffiliateOrder, error) {
	query := "SELECT " + externalOrderColumns + " FROM external_affiliate_orders WHERE id = $1"

	return scanExternalOrder(r.db.QueryRowContext(ctx, query, id))
}

// GetByAccountAndOrderID retrieves an order by account and order ID
func (r *externalAffiliateOrderRepository) GetByAccountAndOrderID(ctx context.Context, accountID, orderID string) (*domain.ExternalAffiliateOrder, error) {
	query := "SELECT " + externalOrderColumns + " FROM external_affiliate_orders WHERE account_id = $1 AND order_id = $2"

	return scanExternalOrder(r.db.QueryRowContext(ctx, query, accountID, orderID))
}

// GetAllByAccountID retrieves all orders for an account
func (r *externalAffiliateOrderRepository) GetAllByAccountID(ctx context.Context, accountID string, limit, offset int) ([]*domain.ExternalAffiliateOrder, error) {
	query := "SELECT " + externalOrderListColumns + `
		FROM external_affiliate_orders WHERE account_id = $1
		ORDER BY order_date DESC
		LIMIT $2 OFFSET $3
	`

	return queryRows(ctx, r.db, scanExternalOrderSummary, query, accountID, limit, offset)
}

// GetRecentByUserID retrieves recent orders for a user
func (r *externalAffiliateOrderRepository) GetRecentByUserID(ctx context.Context, organizationID, userID string, limit int) ([]*domain.ExternalAffiliateOrder, error) {
	query := "SELECT " + prefixColumns("o.", externalOrderListColumns) + `
		FROM external_affiliate_orders o
		JOIN external_affiliate_accounts a ON o.account_id = a.id
		WHERE a.user_id = $1 AND a.organization_id = $3
		ORDER BY o.order_date DESC
		LIMIT $2
	`

	return queryRows(ctx, r.db, scanExternalOrderSummary, query, userID, limit, organizationID)
}

// GetByDateRange retrieves orders within a date range
func (r *externalAffiliateOrderRepository) GetByDateRange(ctx context.Context, accountID string, start, end time.Time) ([]*domain.ExternalAffiliateOrder, error) {
	query := "SELECT " + externalOrderListColumns + `
		FROM external_affiliate_orders WHERE account_id = $1 AND order_date >= $2 AND order_date <= $3
		ORDER BY order_date DESC
	`

	return queryRows(ctx, r.db, scanExternalOrderSummary, query, accountID, start, end)
}

// Update updates an order
func (r *externalAffiliateOrderRepository) Update(ctx context.Context, order *domain.ExternalAffiliateOrder) error {
	query := `
		UPDATE external_affiliate_orders SET
			order_status = $2, order_items = $3, order_amount = $4, commission_amount = $5,
			commission_status = $6, updated_at = $7
		WHERE id = $1
	`

	order.UpdatedAt = time.Now()

	_, err := r.db.ExecContext(ctx, query,
		order.ID, order.OrderStatus, order.OrderItems, order.OrderAmount, order.CommissionAmount,
		order.CommissionStatus, order.UpdatedAt,
	)

	return err
}

// Upsert creates or updates an order
func (r *externalAffiliateOrderRepository) Upsert(ctx context.Context, order *domain.ExternalAffiliateOrder) error {
	existing, err := r.GetByAccountAndOrderID(ctx, order.AccountID, order.OrderID)
	if err == nil {
		order.ID = existing.ID
		order.CreatedAt = existing.CreatedAt
		return r.Update(ctx, order)
	}

	return r.Create(ctx, order)
}

// Delete deletes an order
func (r *externalAffiliateOrderRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM external_affiliate_orders WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

// externalAffiliateSyncLogRepository implements domain.ExternalAffiliateSyncLogRepository
type externalAffiliateSyncLogRepository struct {
	db *sql.DB
}

// NewExternalAffiliateSyncLogRepository creates a new sync log repository
func NewExternalAffiliateSyncLogRepository(db *sql.DB) domain.ExternalAffiliateSyncLogRepository {
	return &externalAffiliateSyncLogRepository{db: db}
}

// Create creates a new sync log
func (r *externalAffiliateSyncLogRepository) Create(ctx context.Context, log *domain.ExternalAffiliateSyncLog) error {
	query := `
		INSERT INTO external_affiliate_sync_logs (
			id, account_id, platform, sync_type, status, started_at, api_calls_count, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	log.CreatedAt = time.Now()

	_, err := r.db.ExecContext(ctx, query,
		log.ID, log.AccountID, log.Platform, log.SyncType, log.Status, log.StartedAt, log.APICallsCount, log.CreatedAt,
	)

	return err
}

// externalSyncLogColumns is the column list that scanExternalSyncLog reads, in its order.
const externalSyncLogColumns = "id, account_id, platform, sync_type, status, started_at, completed_at, duration_ms, " +
	"records_processed, records_created, records_updated, records_failed, error_message, " +
	"api_calls_count, rate_limit_hit, created_at"

// scanExternalSyncLog reads one row of externalSyncLogColumns.
func scanExternalSyncLog(row rowScanner) (*domain.ExternalAffiliateSyncLog, error) {
	log := &domain.ExternalAffiliateSyncLog{}
	var completedAt sql.NullTime
	var durationMs sql.NullInt64
	var errorMessage sql.NullString

	err := row.Scan(
		&log.ID, &log.AccountID, &log.Platform, &log.SyncType, &log.Status, &log.StartedAt,
		&completedAt, &durationMs, &log.RecordsProcessed, &log.RecordsCreated, &log.RecordsUpdated,
		&log.RecordsFailed, &errorMessage, &log.APICallsCount, &log.RateLimitHit, &log.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	if completedAt.Valid {
		log.CompletedAt = &completedAt.Time
	}
	if durationMs.Valid {
		log.DurationMs = durationMs.Int64
	}
	if errorMessage.Valid {
		log.ErrorMessage = errorMessage.String
	}

	return log, nil
}

// GetByID retrieves a sync log by ID
func (r *externalAffiliateSyncLogRepository) GetByID(ctx context.Context, id string) (*domain.ExternalAffiliateSyncLog, error) {
	query := "SELECT " + externalSyncLogColumns + " FROM external_affiliate_sync_logs WHERE id = $1"

	return scanExternalSyncLog(r.db.QueryRowContext(ctx, query, id))
}

// GetRecentByAccountID retrieves recent sync logs for an account
func (r *externalAffiliateSyncLogRepository) GetRecentByAccountID(ctx context.Context, accountID string, limit int) ([]*domain.ExternalAffiliateSyncLog, error) {
	query := "SELECT " + externalSyncLogColumns + `
		FROM external_affiliate_sync_logs WHERE account_id = $1
		ORDER BY started_at DESC
		LIMIT $2
	`

	return queryRows(ctx, r.db, scanExternalSyncLog, query, accountID, limit)
}

// UpdateStatus updates the status of a sync log
func (r *externalAffiliateSyncLogRepository) UpdateStatus(ctx context.Context, id string, status string, completedAt time.Time, recordsCreated, recordsUpdated, recordsFailed int, errorMsg string) error {
	query := `
		UPDATE external_affiliate_sync_logs SET
			status = $2, completed_at = $3, duration_ms = $4, records_created = $5, records_updated = $6,
			records_failed = $7, error_message = $8
		WHERE id = $1
	`

	var errorMsgVal interface{}
	if errorMsg != "" {
		errorMsgVal = errorMsg
	}

	durationMs := completedAt.Sub(completedAt).Milliseconds()

	_, err := r.db.ExecContext(ctx, query,
		id, status, completedAt, durationMs, recordsCreated, recordsUpdated, recordsFailed, errorMsgVal,
	)

	return err
}