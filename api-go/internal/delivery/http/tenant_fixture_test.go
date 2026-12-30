package http

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/testdb"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// isolationAPI is the real router on a real database.
type isolationAPI struct {
	db         *sql.DB
	engine     *gin.Engine
	signingKey string
	columns    map[string][]column // columns of every table
	snapshot   string              // query that fingerprints every table
}

type column struct {
	name, dataType string
	hasDefault     bool
	length         int
}

func newIsolationAPI(t *testing.T) *isolationAPI {
	t.Helper()
	api := &isolationAPI{signingKey: uuid.NewString(), columns: map[string][]column{}}
	t.Setenv("JWT_SECRET", api.signingKey)
	t.Setenv("EMAIL_PROVIDER", "stub")
	t.Setenv("SMS_PROVIDER", "stub")
	t.Setenv("FRONTEND_URL", "https://app.example.test")
	// The social publishing routes exist only when these are set. Random values
	// are enough: no test calls Facebook.
	t.Setenv("FACEBOOK_APP_ID", uuid.NewString())
	t.Setenv("FACEBOOK_APP_SECRET", uuid.NewString())
	gin.DefaultWriter = io.Discard

	api.db = testdb.Open(t)
	api.engine = NewRouter(api.db).GetEngine()

	rows, err := api.db.Query(`
		SELECT c.table_name, c.column_name, c.data_type, c.column_default IS NOT NULL, COALESCE(c.character_maximum_length, 0)
		FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE'
		ORDER BY c.table_name, c.ordinal_position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var table string
		var c column
		if err := rows.Scan(&table, &c.name, &c.dataType, &c.hasDefault, &c.length); err != nil {
			t.Fatal(err)
		}
		api.columns[table] = append(api.columns[table], c)
	}
	var parts []string
	for table := range api.columns {
		parts = append(parts, fmt.Sprintf(`SELECT '%[1]s', COUNT(*), COALESCE(md5(string_agg(x::text, '|' ORDER BY x::text)), '') FROM %[1]s x`, table))
	}
	sort.Strings(parts)
	api.snapshot = strings.Join(parts, " UNION ALL ")
	return api
}

func (api *isolationAPI) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := api.db.Exec(query, args...); err != nil {
		t.Fatalf("%v\n%s", err, query)
	}
}

func (api *isolationAPI) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := api.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, query)
	}
	return n
}

// fingerprint returns the row count and a hash of the content of every table.
func (api *isolationAPI) fingerprint(t *testing.T) map[string]string {
	t.Helper()
	rows, err := api.db.Query(api.snapshot)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tables := map[string]string{}
	for rows.Next() {
		var table, hash string
		var count int
		if err := rows.Scan(&table, &count, &hash); err != nil {
			t.Fatal(err)
		}
		tables[table] = fmt.Sprintf("%d rows %s", count, hash)
	}
	return tables
}

func changedTables(before, after map[string]string) []string {
	var changed []string
	for table := range after {
		if before[table] != after[table] {
			changed = append(changed, table)
		}
	}
	sort.Strings(changed)
	return changed
}

func (api *isolationAPI) request(t *testing.T, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	result := httptest.NewRecorder()
	api.engine.ServeHTTP(result, request)
	return result
}

// tenant is an organization with one user and one or two rows in every table
// that a route can reach. Every text column of those rows holds the marker.
type tenant struct {
	marker, org, user, bearer string
	ids                       map[string]string
}

// isIn tells whether a response holds a row of the tenant. A few rows have no
// text and show only the organization.
func (x *tenant) isIn(response string) bool {
	return strings.Contains(response, x.marker) || strings.Contains(response, x.org)
}

func (api *isolationAPI) newUser(t *testing.T, name string) *tenant {
	t.Helper()
	x := &tenant{marker: name + "-" + uuid.NewString()[:8], user: uuid.NewString(), ids: map[string]string{}}
	email := x.marker + "@example.test"
	api.exec(t, `INSERT INTO users (id, email, password_hash, full_name, role) VALUES ($1, $2, $3, $4, 'admin')`,
		x.user, email, uuid.NewString(), x.marker)

	// The role is "admin" for everyone: the admin role is global in this
	// application, so it must not be what separates two organizations.
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": x.user, "email": email, "role": "admin", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(api.signingKey))
	if err != nil {
		t.Fatal(err)
	}
	x.bearer = signed
	return x
}

func (api *isolationAPI) newEmptyTenant(t *testing.T, name string) *tenant {
	t.Helper()
	x := api.newUser(t, name)
	x.org = uuid.NewString()
	api.exec(t, `INSERT INTO organizations (id, name, slug) VALUES ($1, $2, $3)`, x.org, x.marker, x.marker)
	api.exec(t, `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, x.org, x.user)
	return x
}

type row map[string]any

// insert adds a row and remembers its ID under key. Text columns that the
// caller leaves out and that have no default get the marker, and the tenant's
// organization is filled in wherever the table has a column for it.
func (api *isolationAPI) insert(t *testing.T, x *tenant, key, table string, values row) string {
	t.Helper()
	id := uuid.NewString()
	var names, holders []string
	var args []any
	add := func(name string, value any) {
		names = append(names, name)
		args = append(args, value)
		holders = append(holders, fmt.Sprintf("$%d", len(args)))
	}
	known := map[string]bool{}
	for _, c := range api.columns[table] {
		known[c.name] = true
		value, given := values[c.name]
		switch {
		case given:
			add(c.name, value)
		case c.name == "id":
			add(c.name, id)
		case c.name == "organization_id" || c.name == "org_id":
			add(c.name, x.org)
		case c.hasDefault:
		case c.dataType == "text" || c.dataType == "character varying":
			text := x.marker
			if c.length > 0 && len(text) > c.length {
				text = text[:c.length]
			}
			add(c.name, text)
		}
	}
	for name := range values {
		if !known[name] {
			t.Fatalf("fixture: %s has no column %s", table, name)
		}
	}
	api.exec(t, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(names, ", "), strings.Join(holders, ", ")), args...)
	x.ids[key] = id
	return id
}

func (api *isolationAPI) newTenant(t *testing.T, name string) *tenant {
	t.Helper()
	x := api.newEmptyTenant(t, name)
	now := time.Now().UTC().Truncate(time.Second)
	later := now.AddDate(0, 1, 0)
	add := func(key, table string, values row) string { return api.insert(t, x, key, table, values) }

	add("notification", "notifications", row{"user_id": x.user, "type": "sent", "link": "/sms"})
	campaign := add("campaign", "campaigns", row{"user_id": x.user, "type": "Email", "status": "active", "budget": 100, "spent": 40, "clicks": 10, "conversions": 2, "start_date": now})
	add("ab-test", "ab_tests", row{"user_id": x.user, "campaign_id": campaign, "variant": "A", "status": "draft", "start_date": now})
	group := add("group", "campaign_groups", row{"objective": "awareness"})
	unified := add("unified", "unified_campaignes", row{"group_id": group, "channel_category": "online", "channel": "email", "owner_id": x.user, "created_by": x.user, "start_date": now, "end_date": later})
	// Budget transactions refer to the first one, so only this one can be deleted.
	add("unified-unused", "unified_campaignes", row{"channel_category": "online", "channel": "email", "owner_id": x.user, "created_by": x.user})

	period := add("period", "budget_periods", row{"period_type": "monthly", "start_date": now, "end_date": later, "total_budget": 1000, "created_by": x.user})
	allocation := add("allocation", "budget_allocations", row{"period_id": period, "channel_category": "online", "allocated_amount": 500})
	add("transaction", "budget_transactions", row{"campaign_id": unified, "allocation_id": allocation, "amount": 25})
	add("budget-alert", "budget_alerts", row{"period_id": period, "campaign_id": unified, "alert_type": "threshold", "threshold_percent": 80})

	add("event", "marketing_calendar", row{"campaign_id": unified, "event_type": "custom", "start_time": now, "end_time": later, "created_by": x.user})
	add("view", "calendar_views", row{"user_id": x.user, "view_type": "month"})
	workflow := add("workflow", "approval_workflows", row{"trigger_type": "custom", "approval_order": "any"})
	step := add("step", "approval_steps", row{"workflow_id": workflow, "step_order": 1, "approver_user": x.user})
	request := add("request", "approval_requests", row{"workflow_id": workflow, "entity_id": unified, "submitted_by": x.user})
	colleague := api.newUser(t, name+"-colleague")
	add("response", "approval_responses", row{"request_id": request, "step_id": step, "approver_id": colleague.user, "action": "commented"})

	affiliate := add("affiliate", "affiliates", row{"user_id": x.user, "status": "active", "total_clicks": 9, "total_signups": 3, "total_conversions": 1, "total_earnings": 12})
	link := add("link", "affiliate_links", row{"affiliate_id": affiliate, "campaign_id": campaign})
	referral := add("referral", "referrals", row{"affiliate_id": affiliate, "affiliate_link_id": link, "referred_user_id": x.user, "signup_timestamp": now, "conversion_timestamp": now})
	add("commission", "commissions", row{"affiliate_id": affiliate, "referral_id": referral, "amount": 12})
	add("affiliate-settings", "affiliate_settings", row{"program_name": x.marker})

	account := add("account", "external_affiliate_accounts", row{"user_id": x.user, "platform": "custom", "status": "active", "total_earnings": 77, "total_orders": 5})
	product := add("product", "external_affiliate_products", row{"account_id": account, "platform": "custom", "original_price": 10, "sale_price": 9, "total_earnings": 5})
	add("order", "external_affiliate_orders", row{"account_id": account, "product_id": product, "platform": "custom", "order_status": "confirmed", "order_date": now, "order_amount": 9, "product_amount": 9, "shipping_amount": 0, "discount_amount": 0, "commission_rate": 0.1})
	add("earnings", "external_affiliate_earnings", row{"account_id": account, "platform": "custom", "date": now.AddDate(0, 0, -1), "gross_sales": 9, "commission_earned": 1})
	add("sync-log", "external_affiliate_sync_logs", row{"account_id": account, "platform": "custom", "sync_type": "full", "status": "success", "started_at": now, "completed_at": now, "duration_ms": 5})

	list := add("list", "email_lists", nil)
	subscriber := add("subscriber", "email_subscribers", row{"email": x.marker + "@subscriber.example.test", "consent_state": "granted", "consent_at": now})
	api.exec(t, `INSERT INTO email_list_subscribers (list_id, subscriber_id) VALUES ($1, $2)`, list, subscriber)
	noUTM := func(values row) row {
		for _, name := range []string{"utm_source", "utm_medium", "utm_campaign", "utm_content"} {
			values[name] = nil
		}
		return values
	}
	first := add("email-campaign", "email_campaigns", noUTM(row{"status": "draft", "delivered_count": 1, "html_content": "<p>" + x.marker + "</p>"}))
	second := add("email-campaign-2", "email_campaigns", row{"status": "draft", "delivered_count": 1})
	api.exec(t, `INSERT INTO email_campaign_lists (campaign_id, list_id) VALUES ($1, $2)`, first, list)
	add("email-ab-test", "email_campaign_ab_tests", row{"campaign_id_a": first, "campaign_id_b": second, "status": "running", "winner": nil})
	add("send", "email_sends", row{"campaign_id": second, "subscriber_id": subscriber, "status": "sent"})

	social := add("social-account", "social_accounts", row{"platform": "facebook", "account_type": "business"})
	add("social-analytics", "social_analytics", row{"account_id": social, "platform": "facebook", "impressions": 700, "engagement_count": 70})
	add("social-post", "social_posts", row{"status": "draft", "media_type": "image", "recurring_pattern": "weekly"})
	publisher := add("publish-account", "social_publish_accounts", row{"platform": "linkedin", "token_expiry": later, "status": "connected"})
	// An unknown platform stops before any call leaves the process.
	add("publish-post", "social_publish_posts", row{"account_id": publisher, "platform": "none", "status": "published"})
	add("scheduled-post", "social_publish_posts", row{"account_id": publisher, "platform": "none", "status": "scheduled", "scheduled_at": later})

	page := add("page", "landing_pages", row{"status": "published", "view_count": 4})
	add("lead", "landing_page_leads", row{"page_id": page})
	add("automation", "automation_workflows", row{"trigger_type": "form_submission"})
	influencer := add("influencer", "influencers", nil)
	giveaway := add("influencer-campaign", "influencer_campaigns", row{"status": "active", "campaign_type": "giveaway", "total_reach": 800, "spent": 80})
	add("collaboration", "influencer_collaborations", row{"campaign_id": giveaway, "influencer_id": influencer})

	platform := add("ad-platform", "ad_platforms", row{"platform": "google_ads", "status": "connected"})
	add("ad-campaign", "ad_campaigns", row{"platform_id": platform, "unified_campaign_id": unified, "status": "draft"})
	smsList := add("sms-list", "sms_lists", nil)
	add("sms-subscriber", "sms_subscribers", row{"list_id": smsList})
	add("sms-campaign", "sms_campaigns", row{"list_id": smsList, "status": "draft"})

	// One of everything that goes out in the states that the approval steps need.
	for _, status := range []string{"draft", "waiting"} {
		mail := add("email-"+status, "email_campaigns", noUTM(row{"status": "draft"}))
		api.exec(t, `INSERT INTO email_campaign_lists (campaign_id, list_id) VALUES ($1, $2)`, mail, list)
		add("sms-"+status, "sms_campaigns", row{"list_id": smsList, "status": "draft"})
		add("publish-"+status, "social_publish_posts", row{"account_id": publisher, "platform": "none", "status": "draft"})
		add("post-"+status, "social_posts", row{"status": "draft", "media_type": "image", "recurring_pattern": "weekly"})
	}
	for key, table := range map[string]string{"email": "email_campaigns", "sms": "sms_campaigns", "publish": "social_publish_posts", "post": "social_posts"} {
		api.exec(t, `UPDATE `+table+` SET status = 'awaiting_approval', submitted_by = $2, submitted_at = NOW() WHERE id = $1`, x.ids[key+"-waiting"], x.user)
	}
	for key, table := range map[string]string{"email-campaign": "email_campaigns", "sms-campaign": "sms_campaigns", "scheduled-post": "social_publish_posts", "social-post": "social_posts"} {
		api.exec(t, `UPDATE `+table+` SET status = 'approved', approved_by = $2, approved_at = NOW() WHERE id = $1`, x.ids[key], x.user)
	}
	return x
}

func isSuccess(code int) bool { return code >= http.StatusOK && code < http.StatusMultipleChoices }
