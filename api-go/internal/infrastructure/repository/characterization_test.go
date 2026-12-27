package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// Characterization tests: they record what the affiliate, referral, commission,
// campaign and external affiliate repositories send to the database (SQL text
// with white space collapsed, arguments in order) and what they return for rows,
// NULLs, no row, an empty result and errors. They were written against the code
// before the row scan and the query loop were moved into shared helpers.

var (
	t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	t1 = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	t2 = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
)

func tp(t time.Time) *time.Time { return &t }

var errBoom = errors.New("boom")

// Column lists as the queries used to spell them.
const (
	wantAffiliateCols   = "id, user_id, organization_id, affiliate_code, status, commission_rate, commission_type, fixed_commission_amount, total_clicks, total_signups, total_conversions, total_earnings, total_paid, balance, minimum_payout, paypal_email, bank_name, bank_account, bank_routing, tax_id, website, description, created_at, updated_at, approved_at, approved_by"
	wantReferralCols    = "id, affiliate_id, affiliate_link_id, referred_user_id, referral_code, status, click_timestamp, signup_timestamp, conversion_timestamp, order_id, order_amount, commission_amount, commission_status, ip_address, user_agent, referrer_url, created_at, updated_at"
	wantCommissionCols  = "id, affiliate_id, referral_id, amount, status, type, description, reference_id, created_at, updated_at, approved_at, approved_by, paid_at, payout_id"
	wantCampaignCols    = "id, organization_id, name, type, status, budget, spent, impressions, clicks, conversions, start_date, end_date, created_at, updated_at"
	wantLinkCols        = "id, affiliate_id, campaign_id, link_code, name, destination_url, click_count, signup_count, conversion_count, earnings, is_active, created_at, updated_at"
	wantAccountCols     = "id, user_id, organization_id, platform, platform_account_id, platform_account_name, platform_username, status, api_key, api_secret, access_token, refresh_token, token_expires_at, auto_sync, sync_interval_minutes, last_sync_at, last_sync_status, last_sync_error, total_earnings, total_orders, total_clicks, total_products, pending_commission, created_at, updated_at"
	wantAccountListCols = "id, user_id, organization_id, platform, platform_account_id, platform_account_name, platform_username, status, auto_sync, sync_interval_minutes, last_sync_at, last_sync_status, last_sync_error, total_earnings, total_orders, total_clicks, total_products, pending_commission, created_at, updated_at"
	wantOrderCols       = "id, account_id, product_id, platform, order_id, parent_order_id, order_status, order_date, order_items, order_amount, product_amount, shipping_amount, discount_amount, currency, commission_rate, commission_amount, commission_status, commission_paid_at, customer_id, traffic_source, utm_source, utm_medium, utm_campaign, synced_at, created_at, updated_at"
	wantOrderListCols   = "id, account_id, product_id, platform, order_id, parent_order_id, order_status, order_date, order_items, order_amount, product_amount, shipping_amount, discount_amount, currency, commission_rate, commission_amount, commission_status, customer_id, traffic_source, utm_source, utm_medium, utm_campaign, synced_at, created_at, updated_at"
	wantOrderListColsO  = "o.id, o.account_id, o.product_id, o.platform, o.order_id, o.parent_order_id, o.order_status, o.order_date, o.order_items, o.order_amount, o.product_amount, o.shipping_amount, o.discount_amount, o.currency, o.commission_rate, o.commission_amount, o.commission_status, o.customer_id, o.traffic_source, o.utm_source, o.utm_medium, o.utm_campaign, o.synced_at, o.created_at, o.updated_at"
	wantSyncLogCols     = "id, account_id, platform, sync_type, status, started_at, completed_at, duration_ms, records_processed, records_created, records_updated, records_failed, error_message, api_calls_count, rate_limit_hit, created_at"
)

type charRow struct {
	row  []driver.Value
	want any
}

func affiliateCase(full bool) charRow {
	row := []driver.Value{"a1", "u1", "o1", "CODE", "active", 0.1, "percentage", 5.5, int64(10), int64(20), int64(30), 100.5, 40.25, 60.25, 50.0, "p@x", "Bank", "123", "456", "TAX", "https://w", "desc", t0, t1, nil, nil}
	want := &domain.Affiliate{ID: "a1", UserID: "u1", OrganizationID: "o1", AffiliateCode: "CODE", Status: "active", CommissionRate: 0.1, CommissionType: "percentage", FixedCommissionAmount: 5.5, TotalClicks: 10, TotalSignups: 20, TotalConversions: 30, TotalEarnings: 100.5, TotalPaid: 40.25, Balance: 60.25, MinimumPayout: 50, PaypalEmail: "p@x", BankName: "Bank", BankAccount: "123", BankRouting: "456", TaxID: "TAX", Website: "https://w", Description: "desc", CreatedAt: t0, UpdatedAt: t1}
	if full {
		row[24], row[25] = t2, "admin"
		want.ApprovedAt, want.ApprovedBy = tp(t2), "admin"
	}
	return charRow{row, want}
}

func referralCase(full bool) charRow {
	row := []driver.Value{"r1", "a1", nil, nil, "RC", "pending", t0, nil, nil, nil, 10.5, 1.5, "pending", nil, nil, nil, t1, t2}
	want := &domain.Referral{ID: "r1", AffiliateID: "a1", ReferralCode: "RC", Status: "pending", ClickTimestamp: t0, OrderAmount: 10.5, CommissionAmount: 1.5, CommissionStatus: "pending", CreatedAt: t1, UpdatedAt: t2}
	if full {
		row[2], row[3], row[7], row[8], row[9], row[13], row[14], row[15] = "l1", "u2", t1, t2, "ord1", "1.2.3.4", "UA", "https://r"
		want.AffiliateLinkID, want.ReferredUserID, want.SignupTimestamp, want.ConversionTimestamp = "l1", "u2", tp(t1), tp(t2)
		want.OrderID, want.IPAddress, want.UserAgent, want.ReferrerURL = "ord1", "1.2.3.4", "UA", "https://r"
	}
	return charRow{row, want}
}

func commissionCase(full bool) charRow {
	row := []driver.Value{"c1", "a1", nil, 12.5, "pending", "referral", nil, nil, t0, t1, nil, nil, nil, nil}
	want := &domain.Commission{ID: "c1", AffiliateID: "a1", Amount: 12.5, Status: "pending", Type: "referral", CreatedAt: t0, UpdatedAt: t1}
	if full {
		row[2], row[6], row[7], row[10], row[11], row[12], row[13] = "r1", "desc", "ref", t2, "admin", t2, "p1"
		want.ReferralID, want.Description, want.ReferenceID, want.ApprovedAt, want.ApprovedBy, want.PaidAt, want.PayoutID = "r1", "desc", "ref", tp(t2), "admin", tp(t2), "p1"
	}
	return charRow{row, want}
}

func campaignCase(full bool) charRow {
	row := []driver.Value{"c1", "o1", "Name", "Email", "active", 100.0, 25.5, int64(1000), int64(50), int64(5), t0, nil, t1, t2}
	want := &domain.Campaign{ID: "c1", OrganizationID: "o1", Name: "Name", Type: "Email", Status: "active", Budget: 100, Spent: 25.5, Impressions: 1000, Clicks: 50, Conversions: 5, StartDate: t0, CreatedAt: t1, UpdatedAt: t2}
	if full {
		row[11] = t2
		want.EndDate = tp(t2)
	}
	return charRow{row, want}
}

func accountCase(full bool) charRow {
	row := []driver.Value{"e1", "u1", "o1", "shopee", "pa1", "Shop", "shopper", "active", "key", "secret", "access", "refresh", nil, true, int64(30), nil, "success", nil, 10.5, int64(3), int64(40), int64(5), 2.5, t0, t1}
	want := &domain.ExternalAffiliateAccount{ID: "e1", UserID: "u1", OrganizationID: "o1", Platform: "shopee", PlatformAccountID: "pa1", PlatformAccountName: "Shop", PlatformUsername: "shopper", Status: "active", APIKey: "key", APISecret: "secret", AccessToken: "access", RefreshToken: "refresh", AutoSync: true, SyncIntervalMins: 30, LastSyncStatus: "success", TotalEarnings: 10.5, TotalOrders: 3, TotalClicks: 40, TotalProducts: 5, PendingCommission: 2.5, CreatedAt: t0, UpdatedAt: t1}
	if full {
		row[12], row[15], row[17] = t2, t1, "oops"
		want.TokenExpiresAt, want.LastSyncAt, want.LastSyncError = tp(t2), tp(t1), "oops"
	}
	return charRow{row, want}
}

func accountListCase(full bool) charRow {
	row := []driver.Value{"e1", "u1", "o1", "shopee", "pa1", "Shop", "shopper", "active", true, int64(30), nil, "success", nil, 10.5, int64(3), int64(40), int64(5), 2.5, t0, t1}
	want := &domain.ExternalAffiliateAccount{ID: "e1", UserID: "u1", OrganizationID: "o1", Platform: "shopee", PlatformAccountID: "pa1", PlatformAccountName: "Shop", PlatformUsername: "shopper", Status: "active", AutoSync: true, SyncIntervalMins: 30, LastSyncStatus: "success", TotalEarnings: 10.5, TotalOrders: 3, TotalClicks: 40, TotalProducts: 5, PendingCommission: 2.5, CreatedAt: t0, UpdatedAt: t1}
	if full {
		row[10], row[12] = t1, "oops"
		want.LastSyncAt, want.LastSyncError = tp(t1), "oops"
	}
	return charRow{row, want}
}

func orderCase(full bool) charRow {
	row := []driver.Value{"x1", "e1", nil, "shopee", "ord1", nil, "done", nil, int64(3), 100.0, 90.0, 5.0, 1.0, "THB", 0.1, 10.0, "pending", nil, nil, nil, nil, nil, nil, t0, t1, t2}
	want := &domain.ExternalAffiliateOrder{ID: "x1", AccountID: "e1", Platform: "shopee", OrderID: "ord1", OrderStatus: "done", OrderItems: 3, OrderAmount: 100, ProductAmount: 90, ShippingAmount: 5, DiscountAmount: 1, Currency: "THB", CommissionRate: 0.1, CommissionAmount: 10, CommissionStatus: "pending", SyncedAt: t0, CreatedAt: t1, UpdatedAt: t2}
	if full {
		row[2], row[5], row[7], row[17], row[18], row[19], row[20], row[21], row[22] = "p1", "par1", t1, t2, "cust", "ads", "src", "med", "camp"
		want.ProductID, want.ParentOrderID, want.OrderDate, want.CommissionPaidAt = "p1", "par1", tp(t1), tp(t2)
		want.CustomerID, want.TrafficSource, want.UTMSource, want.UTMMedium, want.UTMCampaign = "cust", "ads", "src", "med", "camp"
	}
	return charRow{row, want}
}

// orderListCase is the same order without commission_paid_at.
func orderListCase(full bool) charRow {
	c := orderCase(full)
	row := append(append([]driver.Value{}, c.row[:17]...), c.row[18:]...)
	want := *c.want.(*domain.ExternalAffiliateOrder)
	want.CommissionPaidAt = nil
	return charRow{row, &want}
}

func syncLogCase(full bool) charRow {
	row := []driver.Value{"s1", "e1", "shopee", "full", "success", t0, nil, nil, int64(10), int64(6), int64(3), int64(1), nil, int64(7), true, t1}
	want := &domain.ExternalAffiliateSyncLog{ID: "s1", AccountID: "e1", Platform: "shopee", SyncType: "full", Status: "success", StartedAt: t0, RecordsProcessed: 10, RecordsCreated: 6, RecordsUpdated: 3, RecordsFailed: 1, APICallsCount: 7, RateLimitHit: true, CreatedAt: t1}
	if full {
		row[6], row[7], row[12] = t2, int64(1234), "failed"
		want.CompletedAt, want.DurationMs, want.ErrorMessage = tp(t2), 1234, "failed"
	}
	return charRow{row, want}
}

func leaderboardRows() ([][]driver.Value, []domain.AffiliateLeaderboard) {
	return [][]driver.Value{{"a1", "CODE", "Ann Lee", int64(3), 99.5}, {"a2", "CODE2", "Unknown", int64(0), 0.0}},
		[]domain.AffiliateLeaderboard{{AffiliateID: "a1", AffiliateCode: "CODE", Name: "Ann Lee", Conversions: 3, Earnings: 99.5}, {AffiliateID: "a2", AffiliateCode: "CODE2", Name: "Unknown"}}
}

type oneCase struct {
	name   string
	query  string
	args   []any
	build  func(full bool) charRow
	noRows error
	call   func(*sql.DB) (any, error)
}

type listCase struct {
	name  string
	query string
	args  []any
	build func(full bool) charRow
	call  func(*sql.DB) (any, error)
}

func sel(cols, rest string) string { return "SELECT " + cols + " " + rest }

func oneCases() []oneCase {
	ctx := context.Background()
	return []oneCase{
		{"affiliate GetByID", sel(wantAffiliateCols, "FROM affiliates WHERE id = $1 AND organization_id = $2"), []any{"a1", "o1"}, affiliateCase, domain.ErrNotFound,
			func(db *sql.DB) (any, error) { return NewAffiliateRepository(db).GetByID(ctx, "o1", "a1") }},
		{"affiliate GetByIDForTracking", sel(wantAffiliateCols, "FROM affiliates WHERE id = $1"), []any{"a1"}, affiliateCase, domain.ErrNotFound,
			func(db *sql.DB) (any, error) { return NewAffiliateRepository(db).GetByIDForTracking(ctx, "a1") }},
		{"affiliate GetByUserID", sel(wantAffiliateCols, "FROM affiliates WHERE user_id = $1 AND organization_id = $2"), []any{"u1", "o1"}, affiliateCase, domain.ErrNotFound,
			func(db *sql.DB) (any, error) { return NewAffiliateRepository(db).GetByUserID(ctx, "o1", "u1") }},
		{"affiliate GetByCode", sel(wantAffiliateCols, "FROM affiliates WHERE affiliate_code = $1"), []any{"CODE"}, affiliateCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) { return NewAffiliateRepository(db).GetByCode(ctx, "CODE") }},
		{"referral GetByID", sel(wantReferralCols, "FROM referrals WHERE id = $1"), []any{"r1"}, referralCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) { return NewReferralRepository(db).GetByID(ctx, "r1") }},
		{"referral GetByReferralCode", sel(wantReferralCols, "FROM referrals WHERE referral_code = $1 ORDER BY created_at DESC LIMIT 1"), []any{"RC"}, referralCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) { return NewReferralRepository(db).GetByReferralCode(ctx, "RC") }},
		{"commission GetByID", sel(wantCommissionCols, "FROM commissions WHERE id = $1"), []any{"c1"}, commissionCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) { return NewCommissionRepository(db).GetByID(ctx, "c1") }},
		{"campaign GetByID", sel(wantCampaignCols, "FROM campaigns WHERE id = $1 AND organization_id = $2"), []any{"c1", "o1"}, campaignCase, domain.ErrNotFound,
			func(db *sql.DB) (any, error) { return NewCampaignRepository(db).GetByID(ctx, "o1", "c1") }},
		{"account GetByID", sel(wantAccountCols, "FROM external_affiliate_accounts WHERE id = $1 AND organization_id = $2"), []any{"e1", "o1"}, accountCase, domain.ErrNotFound,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateAccountRepository(db).GetByID(ctx, "o1", "e1")
			}},
		{"account GetByUserIDAndPlatform", sel(wantAccountCols, "FROM external_affiliate_accounts WHERE user_id = $1 AND platform = $2 AND organization_id = $3"), []any{"u1", "shopee", "o1"}, accountCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateAccountRepository(db).GetByUserIDAndPlatform(ctx, "o1", "u1", "shopee")
			}},
		{"order GetByID", sel(wantOrderCols, "FROM external_affiliate_orders WHERE id = $1"), []any{"x1"}, orderCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) { return NewExternalAffiliateOrderRepository(db).GetByID(ctx, "x1") }},
		{"order GetByAccountAndOrderID", sel(wantOrderCols, "FROM external_affiliate_orders WHERE account_id = $1 AND order_id = $2"), []any{"e1", "ord1"}, orderCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateOrderRepository(db).GetByAccountAndOrderID(ctx, "e1", "ord1")
			}},
		{"sync log GetByID", sel(wantSyncLogCols, "FROM external_affiliate_sync_logs WHERE id = $1"), []any{"s1"}, syncLogCase, sql.ErrNoRows,
			func(db *sql.DB) (any, error) { return NewExternalAffiliateSyncLogRepository(db).GetByID(ctx, "s1") }},
	}
}

func listCases() []listCase {
	ctx := context.Background()
	return []listCase{
		{"affiliate GetAllByOrganizationID", sel(wantAffiliateCols, "FROM affiliates WHERE organization_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3"), []any{"o1", int64(10), int64(5)}, affiliateCase,
			func(db *sql.DB) (any, error) {
				return NewAffiliateRepository(db).GetAllByOrganizationID(ctx, "o1", 10, 5)
			}},
		{"affiliate GetByStatus", sel(wantAffiliateCols, "FROM affiliates WHERE organization_id = $1 AND status = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4"), []any{"o1", "active", int64(10), int64(5)}, affiliateCase,
			func(db *sql.DB) (any, error) {
				return NewAffiliateRepository(db).GetByStatus(ctx, "o1", "active", 10, 5)
			}},
		{"referral GetAllByAffiliateID", sel(wantReferralCols, "FROM referrals WHERE affiliate_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3"), []any{"a1", int64(10), int64(5)}, referralCase,
			func(db *sql.DB) (any, error) { return NewReferralRepository(db).GetAllByAffiliateID(ctx, "a1", 10, 5) }},
		{"referral GetByStatus", sel(wantReferralCols, "FROM referrals WHERE affiliate_id = $1 AND status = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4"), []any{"a1", "pending", int64(10), int64(5)}, referralCase,
			func(db *sql.DB) (any, error) {
				return NewReferralRepository(db).GetByStatus(ctx, "a1", "pending", 10, 5)
			}},
		{"referral GetRecentByAffiliateID", sel(wantReferralCols, "FROM referrals WHERE affiliate_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3"), []any{"a1", int64(7), int64(0)}, referralCase,
			func(db *sql.DB) (any, error) { return NewReferralRepository(db).GetRecentByAffiliateID(ctx, "a1", 7) }},
		{"commission GetAllByAffiliateID", sel(wantCommissionCols, "FROM commissions WHERE affiliate_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3"), []any{"a1", int64(10), int64(5)}, commissionCase,
			func(db *sql.DB) (any, error) {
				return NewCommissionRepository(db).GetAllByAffiliateID(ctx, "a1", 10, 5)
			}},
		{"commission GetByStatus", sel(wantCommissionCols, "FROM commissions WHERE affiliate_id = $1 AND status = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4"), []any{"a1", "approved", int64(10), int64(5)}, commissionCase,
			func(db *sql.DB) (any, error) {
				return NewCommissionRepository(db).GetByStatus(ctx, "a1", "approved", 10, 5)
			}},
		{"commission GetPendingByAffiliateID", sel(wantCommissionCols, "FROM commissions WHERE affiliate_id = $1 AND status = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4"), []any{"a1", "pending", int64(1000), int64(0)}, commissionCase,
			func(db *sql.DB) (any, error) { return NewCommissionRepository(db).GetPendingByAffiliateID(ctx, "a1") }},
		{"commission GetRecentByAffiliateID", sel(wantCommissionCols, "FROM commissions WHERE affiliate_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3"), []any{"a1", int64(7), int64(0)}, commissionCase,
			func(db *sql.DB) (any, error) { return NewCommissionRepository(db).GetRecentByAffiliateID(ctx, "a1", 7) }},
		{"campaign GetAllByOrganizationID", sel(wantCampaignCols, "FROM campaigns WHERE organization_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3"), []any{"o1", int64(10), int64(5)}, campaignCase,
			func(db *sql.DB) (any, error) {
				return NewCampaignRepository(db).GetAllByOrganizationID(ctx, "o1", 10, 5)
			}},
		{"campaign GetByStatus", sel(wantCampaignCols, "FROM campaigns WHERE organization_id = $1 AND status = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4"), []any{"o1", "active", int64(10), int64(5)}, campaignCase,
			func(db *sql.DB) (any, error) {
				return NewCampaignRepository(db).GetByStatus(ctx, "o1", "active", 10, 5)
			}},
		{"campaign GetByType", sel(wantCampaignCols, "FROM campaigns WHERE organization_id = $1 AND type = $2 ORDER BY created_at DESC LIMIT $3 OFFSET $4"), []any{"o1", "Email", int64(10), int64(5)}, campaignCase,
			func(db *sql.DB) (any, error) { return NewCampaignRepository(db).GetByType(ctx, "o1", "Email", 10, 5) }},
		{"account GetAllByUserID", sel(wantAccountListCols, "FROM external_affiliate_accounts WHERE user_id = $1 AND organization_id = $2 ORDER BY created_at DESC"), []any{"u1", "o1"}, accountListCase,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateAccountRepository(db).GetAllByUserID(ctx, "o1", "u1")
			}},
		{"account GetAllByOrganizationID", sel(wantAccountListCols, "FROM external_affiliate_accounts WHERE organization_id = $1 ORDER BY created_at DESC"), []any{"o1"}, accountListCase,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateAccountRepository(db).GetAllByOrganizationID(ctx, "o1")
			}},
		{"order GetAllByAccountID", sel(wantOrderListCols, "FROM external_affiliate_orders WHERE account_id = $1 ORDER BY order_date DESC LIMIT $2 OFFSET $3"), []any{"e1", int64(10), int64(5)}, orderListCase,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateOrderRepository(db).GetAllByAccountID(ctx, "e1", 10, 5)
			}},
		{"order GetRecentByUserID", sel(wantOrderListColsO, "FROM external_affiliate_orders o JOIN external_affiliate_accounts a ON o.account_id = a.id WHERE a.user_id = $1 AND a.organization_id = $3 ORDER BY o.order_date DESC LIMIT $2"), []any{"u1", int64(5), "o1"}, orderListCase,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateOrderRepository(db).GetRecentByUserID(ctx, "o1", "u1", 5)
			}},
		{"order GetByDateRange", sel(wantOrderListCols, "FROM external_affiliate_orders WHERE account_id = $1 AND order_date >= $2 AND order_date <= $3 ORDER BY order_date DESC"), []any{"e1", t0, t1}, orderListCase,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateOrderRepository(db).GetByDateRange(ctx, "e1", t0, t1)
			}},
		{"sync log GetRecentByAccountID", sel(wantSyncLogCols, "FROM external_affiliate_sync_logs WHERE account_id = $1 ORDER BY started_at DESC LIMIT $2"), []any{"e1", int64(5)}, syncLogCase,
			func(db *sql.DB) (any, error) {
				return NewExternalAffiliateSyncLogRepository(db).GetRecentByAccountID(ctx, "e1", 5)
			}},
	}
}

func isNil(v any) bool {
	rv := reflect.ValueOf(v)
	return !rv.IsValid() || (rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Slice) && rv.IsNil()
}

func checkCall(t *testing.T, f *fakeDB, query string, args []any) {
	t.Helper()
	if len(f.calls) != 1 {
		t.Fatalf("expected 1 query, got %d", len(f.calls))
	}
	if f.calls[0].query != query {
		t.Errorf("query\n got: %s\nwant: %s", f.calls[0].query, query)
	}
	if !reflect.DeepEqual(f.calls[0].args, args) {
		t.Errorf("args got %#v want %#v", f.calls[0].args, args)
	}
}

func TestCharacterizeSingleRowReads(t *testing.T) {
	for _, c := range oneCases() {
		t.Run(c.name, func(t *testing.T) {
			full, nulls := c.build(true), c.build(false)
			for label, cr := range map[string]charRow{"all columns set": full, "NULL columns": nulls} {
				db, f := newFakeDB(t, fakeReply{rows: [][]driver.Value{cr.row}})
				got, err := c.call(db)
				if err != nil {
					t.Fatalf("%s: %v", label, err)
				}
				if !reflect.DeepEqual(got, cr.want) {
					t.Errorf("%s: got %+v want %+v", label, got, cr.want)
				}
				checkCall(t, f, c.query, c.args)
			}

			db, _ := newFakeDB(t, fakeReply{})
			got, err := c.call(db)
			if !errors.Is(err, c.noRows) || !isNil(got) {
				t.Errorf("no row: got %v, %v want nil, %v", got, err, c.noRows)
			}

			db, _ = newFakeDB(t, fakeReply{err: errBoom})
			got, err = c.call(db)
			if err != errBoom || !isNil(got) {
				t.Errorf("query error: got %v, %v want nil, %v", got, err, errBoom)
			}

			db, _ = newFakeDB(t, fakeReply{rows: [][]driver.Value{{"only one column"}}})
			got, err = c.call(db)
			if err == nil || !isNil(got) {
				t.Errorf("scan error: got %v, %v want nil and an error", got, err)
			}
		})
	}
}

func wantList(t *testing.T, c listCase, rows ...charRow) any {
	t.Helper()
	// Build the expected slice with the type the call returns.
	empty, _ := c.call(mustEmptyDB(t))
	slice := reflect.MakeSlice(reflect.TypeOf(empty), 0, len(rows))
	for _, r := range rows {
		slice = reflect.Append(slice, reflect.ValueOf(r.want))
	}
	return slice.Interface()
}

func mustEmptyDB(t *testing.T) *sql.DB {
	db, _ := newFakeDB(t, fakeReply{})
	return db
}

func TestCharacterizeListReads(t *testing.T) {
	for _, c := range listCases() {
		t.Run(c.name, func(t *testing.T) {
			full, nulls := c.build(true), c.build(false)

			db, f := newFakeDB(t, fakeReply{rows: [][]driver.Value{full.row, nulls.row}})
			got, err := c.call(db)
			if err != nil {
				t.Fatal(err)
			}
			if want := wantList(t, c, full, nulls); !reflect.DeepEqual(got, want) {
				t.Errorf("rows: got %+v want %+v", got, want)
			}
			checkCall(t, f, c.query, c.args)

			db, _ = newFakeDB(t, fakeReply{})
			got, err = c.call(db)
			if err != nil || isNil(got) || reflect.ValueOf(got).Len() != 0 {
				t.Errorf("empty result must be a non-nil empty slice, got %#v, %v", got, err)
			}

			db, _ = newFakeDB(t, fakeReply{err: errBoom})
			got, err = c.call(db)
			if err != errBoom || !isNil(got) {
				t.Errorf("query error: got %v, %v want nil, %v", got, err, errBoom)
			}

			db, _ = newFakeDB(t, fakeReply{rows: [][]driver.Value{{"only one column"}}})
			got, err = c.call(db)
			if err == nil || !isNil(got) {
				t.Errorf("scan error: got %v, %v want nil and an error", got, err)
			}

			db, _ = newFakeDB(t, fakeReply{rows: [][]driver.Value{full.row}, rowsErr: errBoom})
			got, err = c.call(db)
			if err != errBoom || isNil(got) || reflect.ValueOf(got).Len() != 1 {
				t.Errorf("rows.Err: got %#v, %v want the rows read so far and %v", got, err, errBoom)
			}
		})
	}
}

func TestCharacterizeLeaderboard(t *testing.T) {
	ctx := context.Background()
	rows, want := leaderboardRows()
	query := "SELECT a.id, a.affiliate_code, COALESCE(u.first_name || ' ' || u.last_name, 'Unknown') as name, a.total_conversions, a.total_earnings FROM affiliates a LEFT JOIN users u ON a.user_id = u.id WHERE a.organization_id = $1 AND a.status = 'active' ORDER BY a.total_earnings DESC LIMIT $2"

	db, f := newFakeDB(t, fakeReply{rows: rows})
	got, err := NewAffiliateRepository(db).GetLeaderboard(ctx, "o1", 10)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v want %+v", got, err, want)
	}
	checkCall(t, f, query, []any{"o1", int64(10)})

	db, _ = newFakeDB(t, fakeReply{})
	got, err = NewAffiliateRepository(db).GetLeaderboard(ctx, "o1", 10)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("empty: got %#v, %v", got, err)
	}

	db, _ = newFakeDB(t, fakeReply{err: errBoom})
	if got, err = NewAffiliateRepository(db).GetLeaderboard(ctx, "o1", 10); err != errBoom || got != nil {
		t.Errorf("query error: got %#v, %v", got, err)
	}

	db, _ = newFakeDB(t, fakeReply{rows: [][]driver.Value{{"one"}}})
	if got, err = NewAffiliateRepository(db).GetLeaderboard(ctx, "o1", 10); err == nil || got != nil {
		t.Errorf("scan error: got %#v, %v", got, err)
	}

	db, _ = newFakeDB(t, fakeReply{rows: rows[:1], rowsErr: errBoom})
	if got, err = NewAffiliateRepository(db).GetLeaderboard(ctx, "o1", 10); err != errBoom || len(got) != 1 {
		t.Errorf("rows.Err: got %#v, %v", got, err)
	}
}

func TestCharacterizeAffiliateStats(t *testing.T) {
	ctx := context.Background()
	rows, top := leaderboardRows()
	db, f := newFakeDB(t,
		fakeReply{rows: [][]driver.Value{{int64(4), int64(3), int64(200), int64(20), int64(10), 99.5, 40.0, 59.5}}},
		fakeReply{rows: rows},
	)
	got, err := NewAffiliateRepository(db).GetStats(ctx, "o1")
	if err != nil {
		t.Fatal(err)
	}
	want := &domain.AffiliateStats{TotalAffiliates: 4, ActiveAffiliates: 3, TotalClicks: 200, TotalSignups: 20, TotalConversions: 10, TotalEarnings: 99.5, TotalPaid: 40, PendingPayouts: 59.5, ConversionRate: 5, TopAffiliates: top}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v want %+v", got, want)
	}
	if len(f.calls) != 2 || f.calls[1].args[1] != int64(10) {
		t.Errorf("calls: %+v", f.calls)
	}
}

func TestCharacterizeAffiliateDashboard(t *testing.T) {
	ctx := context.Background()
	affiliate, referral, commission := affiliateCase(true), referralCase(true), commissionCase(true)
	referralNulls, commissionNulls := referralCase(false), commissionCase(false)
	linkFull := []driver.Value{"l1", "a1", "camp1", "LC", "Link", "https://d", int64(5), int64(4), int64(3), 12.5, true, t0, t1}
	linkNull := []driver.Value{"l2", "a1", nil, "LC2", "Link2", "https://e", int64(0), int64(0), int64(0), 0.0, false, t1, t2}
	earnings := []driver.Value{t0, 12.5, int64(2)}

	db, f := newFakeDB(t,
		fakeReply{rows: [][]driver.Value{affiliate.row}},
		fakeReply{rows: [][]driver.Value{referral.row, referralNulls.row}},
		fakeReply{rows: [][]driver.Value{commission.row, commissionNulls.row}},
		fakeReply{rows: [][]driver.Value{linkFull, linkNull}},
		fakeReply{rows: [][]driver.Value{earnings}},
	)
	got, err := NewAffiliateRepository(db).GetDashboard(ctx, "o1", "a1")
	if err != nil {
		t.Fatal(err)
	}
	want := &domain.AffiliateDashboard{
		Affiliate:         *affiliate.want.(*domain.Affiliate),
		RecentReferrals:   []domain.Referral{*referral.want.(*domain.Referral), *referralNulls.want.(*domain.Referral)},
		RecentCommissions: []domain.Commission{*commission.want.(*domain.Commission), *commissionNulls.want.(*domain.Commission)},
		TopLinks: []domain.AffiliateLink{
			{ID: "l1", AffiliateID: "a1", CampaignID: "camp1", LinkCode: "LC", Name: "Link", DestinationURL: "https://d", ClickCount: 5, SignupCount: 4, ConversionCount: 3, Earnings: 12.5, IsActive: true, CreatedAt: t0, UpdatedAt: t1},
			{ID: "l2", AffiliateID: "a1", LinkCode: "LC2", Name: "Link2", DestinationURL: "https://e", CreatedAt: t1, UpdatedAt: t2},
		},
		EarningsHistory: []domain.MonthlyEarnings{{Month: "2026-01", Earnings: 12.5, Conversions: 2}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}

	queries := []struct {
		query string
		args  []any
	}{
		{sel(wantAffiliateCols, "FROM affiliates WHERE id = $1 AND organization_id = $2"), []any{"a1", "o1"}},
		{sel(wantReferralCols, "FROM referrals WHERE affiliate_id = $1 ORDER BY created_at DESC LIMIT 10"), []any{"a1"}},
		{sel(wantCommissionCols, "FROM commissions WHERE affiliate_id = $1 ORDER BY created_at DESC LIMIT 10"), []any{"a1"}},
		{sel(wantLinkCols, "FROM affiliate_links WHERE affiliate_id = $1 ORDER BY earnings DESC LIMIT 5"), []any{"a1"}},
		{"SELECT DATE_TRUNC('month', created_at) as month, SUM(amount) as earnings, COUNT(*) as conversions FROM commissions WHERE affiliate_id = $1 AND status != 'cancelled' AND status != 'refunded' GROUP BY DATE_TRUNC('month', created_at) ORDER BY month DESC LIMIT 12", []any{"a1"}},
	}
	if len(f.calls) != len(queries) {
		t.Fatalf("expected %d queries, got %d", len(queries), len(f.calls))
	}
	for i, q := range queries {
		if f.calls[i].query != q.query {
			t.Errorf("query %d\n got: %s\nwant: %s", i, f.calls[i].query, q.query)
		}
		if !reflect.DeepEqual(f.calls[i].args, q.args) {
			t.Errorf("args %d got %#v want %#v", i, f.calls[i].args, q.args)
		}
	}

	// Nothing found in the dashboard's lists: empty slices, never nil.
	db, _ = newFakeDB(t, fakeReply{rows: [][]driver.Value{affiliate.row}}, fakeReply{}, fakeReply{}, fakeReply{}, fakeReply{})
	got, err = NewAffiliateRepository(db).GetDashboard(ctx, "o1", "a1")
	if err != nil || got.RecentReferrals == nil || got.RecentCommissions == nil || got.TopLinks == nil || got.EarningsHistory == nil {
		t.Errorf("empty dashboard lists must not be nil: %+v, %v", got, err)
	}

	// Affiliate of another organization.
	db, _ = newFakeDB(t, fakeReply{})
	if got, err = NewAffiliateRepository(db).GetDashboard(ctx, "o1", "a1"); !errors.Is(err, domain.ErrNotFound) || got != nil {
		t.Errorf("not found: got %+v, %v", got, err)
	}

	// An error in one of the four later queries stops the dashboard.
	for step := 1; step <= 4; step++ {
		replies := []fakeReply{{rows: [][]driver.Value{affiliate.row}}, {}, {}, {}, {}}
		replies[step] = fakeReply{err: errBoom}
		db, _ = newFakeDB(t, replies...)
		if got, err = NewAffiliateRepository(db).GetDashboard(ctx, "o1", "a1"); err != errBoom || got != nil {
			t.Errorf("query %d error: got %+v, %v", step, got, err)
		}
	}
}
