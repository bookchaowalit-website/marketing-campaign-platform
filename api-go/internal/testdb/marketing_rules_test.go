package testdb

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
)

// rules checks the migrations from 020 on, on a database that was in use.
type rules struct {
	*testing.T
	db *sql.DB
}

func (r rules) exec(query string, args ...any) {
	r.Helper()
	if _, err := r.db.Exec(query, args...); err != nil {
		r.Fatalf("%v\n%s", err, query)
	}
}

func (r rules) want(want, query string, args ...any) {
	r.Helper()
	var value sql.NullString
	if err := r.db.QueryRow(query, args...).Scan(&value); err != nil {
		r.Fatalf("%v\n%s", err, query)
	}
	if value.String != want {
		r.Errorf("got %q, want %q\n%s", value.String, want, query)
	}
}

// again runs a migration down and up: neither may fail.
func (r rules) again(name string) {
	r.Helper()
	Apply(r.T, r.db, name+".down.sql")
	Apply(r.T, r.db, name+".up.sql")
}

func TestPeopleWhoLeftBeforeStayOut(t *testing.T) {
	r := rules{t, OpenEmpty(t)}
	Migrate(t, r.db, "", "019")
	org := uuid.NewString()
	r.exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, 'One', 'one')`, org)
	for address, status := range map[string]string{"In@example.test": "active", "Out@example.test": "unsubscribed", "spam@example.test": "complained", "back@example.test": "bounced"} {
		r.exec(`INSERT INTO email_subscribers (organization_id, email, status) VALUES ($1, $2, $3)`, org, address, status)
	}
	Apply(t, r.db, "020_email_unsubscribe.up.sql")
	const left = `SELECT string_agg(email || ' ' || reason, ', ' ORDER BY email) FROM email_suppressions`
	r.want("out@example.test unsubscribed, spam@example.test complained", left)
	r.again("020_email_unsubscribe")
	r.want("out@example.test unsubscribed, spam@example.test complained", left)
	r.exec(`UPDATE email_subscribers SET status = 'unsubscribed' WHERE email = 'In@example.test'`)
	r.want("3", `SELECT COUNT(*) FROM email_suppressions`)
}

func TestNobodyBecomesConsentedByMigration(t *testing.T) {
	r := rules{t, OpenEmpty(t)}
	Migrate(t, r.db, "", "020")
	org := uuid.NewString()
	r.exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, 'One', 'one')`, org)
	for address, status := range map[string]string{"in@example.test": "active", "out@example.test": "unsubscribed", "new@example.test": "pending"} {
		r.exec(`INSERT INTO email_subscribers (organization_id, email, status) VALUES ($1, $2, $3)`, org, address, status)
	}
	Apply(t, r.db, "021_email_consent.up.sql")
	const states = `SELECT string_agg(email || ' ' || consent_state, ', ' ORDER BY email) FROM email_subscribers`
	const want = "in@example.test unknown, new@example.test unknown, out@example.test withdrawn"
	r.want(want, states)
	r.again("021_email_consent")
	r.want(want, states)
}

func TestNotificationMigrationGoesDownAndUp(t *testing.T) {
	r := rules{t, OpenEmpty(t)}
	Migrate(t, r.db, "", "022")
	org, user := uuid.NewString(), uuid.NewString()
	r.exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, 'One', 'one')`, org)
	r.exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1::uuid, 'one@example.test', $1::text, 'One')`, user)
	r.exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')`, org, user)
	r.exec(`INSERT INTO email_campaigns (organization_id, name, subject) VALUES ($1, 'News', 'Hello')`, org)
	Apply(t, r.db, "023_notifications.up.sql")
	r.want("0", `SELECT COUNT(*) FROM notifications`)
	r.again("023_notifications")
	r.exec(`UPDATE email_campaigns SET status = 'awaiting_approval', submitted_by = $1, submitted_at = NOW()`, user)
	r.want("Email campaign waits for approval News", `SELECT title || ' ' || message FROM notifications`)
	Apply(t, r.db, "023_notifications.down.sql")
	r.exec(`UPDATE email_campaigns SET status = 'draft'`)
}

func TestApprovalMigrationKeepsWhatWasThere(t *testing.T) {
	r := rules{t, OpenEmpty(t)}
	Migrate(t, r.db, "", "021")
	org, user, list := uuid.NewString(), uuid.NewString(), uuid.NewString()
	r.exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, 'One', 'one')`, org)
	r.exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1::uuid, 'one@example.test', $1::text, 'One')`, user)
	r.exec(`INSERT INTO email_lists (id, organization_id, name) VALUES ($1, $2, 'News')`, list, org)
	for _, status := range []string{"draft", "scheduled", "sent"} {
		r.exec(`INSERT INTO email_campaigns (organization_id, name, subject, status) VALUES ($1, $2::text, 'Hello', $2::text)`, org, status)
	}
	const states = `SELECT string_agg(name || ' ' || status, ', ' ORDER BY name) FROM email_campaigns`
	const before = "draft draft, scheduled scheduled, sent sent"
	Apply(t, r.db, "022_campaign_approval.up.sql")
	r.want(before, states)
	r.want("0", `SELECT COUNT(*) FROM email_campaigns WHERE approved_at IS NOT NULL OR approved_by IS NOT NULL`)
	r.want("0.00", `SELECT MAX(planned_budget) FROM email_campaigns`)
	// An old plan was never approved, so it cannot start.
	if _, err := r.db.Exec(`UPDATE email_campaigns SET status = 'sending' WHERE name = 'scheduled'`); err == nil {
		t.Error("a campaign planned before 022 went out without an approval")
	}
	if _, err := r.db.Exec(`INSERT INTO email_campaigns (organization_id, name, subject, status) VALUES ($1, 'x', 'x', 'approved')`, org); err == nil {
		t.Error("a campaign was stored as approved by nobody")
	}

	approve := func() {
		r.exec(`UPDATE email_campaigns SET status = 'approved', approved_by = $1, approved_at = NOW() WHERE name = 'draft'`, user)
		r.want("approved", `SELECT status FROM email_campaigns WHERE name = 'draft'`)
	}
	approve()
	r.exec(`INSERT INTO email_campaign_lists (campaign_id, list_id) SELECT id, $1 FROM email_campaigns WHERE name = 'draft'`, list)
	r.want("draft", `SELECT status FROM email_campaigns WHERE name = 'draft'`)
	approve()
	r.exec(`DELETE FROM email_lists WHERE id = $1`, list)
	r.want("draft", `SELECT status FROM email_campaigns WHERE name = 'draft'`)
	approve()
	r.exec(`DELETE FROM users WHERE id = $1`, user)
	r.want("draft", `SELECT status FROM email_campaigns WHERE name = 'draft'`)

	r.exec(`UPDATE email_campaigns SET status = 'awaiting_approval' WHERE name = 'draft'`)
	r.again("022_campaign_approval")
	r.want(before, states)
}
