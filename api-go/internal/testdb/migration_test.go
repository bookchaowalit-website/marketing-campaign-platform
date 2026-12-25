package testdb

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
)

const demoOrganization = "00000000-0000-0000-0000-000000000001"

// Migration 017 on a database that was in use: every user gets a home, nothing
// is deleted and no existing row changes hands.
func TestTenantIsolationMigration(t *testing.T) {
	db := OpenEmpty(t)
	Migrate(t, db, "", "016")

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("%v\n%s", err, query)
		}
	}
	text := func(query string, args ...any) string {
		t.Helper()
		var value sql.NullString
		if err := db.QueryRow(query, args...).Scan(&value); err != nil {
			t.Fatalf("%v\n%s", err, query)
		}
		return value.String
	}

	named, unnamed, member, removed := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for id, name := range map[string]string{named: "Reader One", unnamed: "  ", member: "Reader Two", removed: "Reader Three"} {
		exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1, $2, $3, $4)`, id, id+"@example.test", uuid.NewString(), name)
	}
	exec(`INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'member')`, demoOrganization, member)
	exec(`INSERT INTO organization_members (organization_id, user_id, role, is_active) VALUES ($1, $2, 'member', false)`, demoOrganization, removed)
	// Left the demo organization, then joined another one that still counts.
	moved, second, movedTest := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO users (id, email, password_hash, full_name) VALUES ($1, $2, $3, 'Reader Four')`, moved, moved+"@example.test", uuid.NewString())
	exec(`INSERT INTO organizations (id, name, slug) VALUES ($1, 'Second', 'second')`, second)
	exec(`INSERT INTO organization_members (organization_id, user_id, role, is_active, joined_at) VALUES ($1, $2, 'member', false, NOW() - INTERVAL '2 days')`, demoOrganization, moved)
	exec(`INSERT INTO organization_members (organization_id, user_id, role, joined_at) VALUES ($1, $2, 'member', NOW() - INTERVAL '1 day')`, second, moved)
	exec(`INSERT INTO ab_tests (id, user_id, name, variant, status, start_date) VALUES ($1, $2, 'Moved', 'A', 'draft', NOW())`, movedTest, moved)
	ownTest, orphanTest, campaign, orphanCampaign := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO campaigns (id, name, type, start_date, organization_id, user_id) VALUES ($1, 'Kept', 'Email', NOW(), $2, $3)`, campaign, demoOrganization, named)
	exec(`INSERT INTO campaigns (id, name, type, start_date) VALUES ($1, 'Old', 'Email', NOW())`, orphanCampaign)
	exec(`INSERT INTO ab_tests (id, user_id, name, variant, status, start_date) VALUES ($1, $2, 'Own', 'A', 'draft', NOW())`, ownTest, named)
	exec(`INSERT INTO ab_tests (id, name, variant, status, start_date) VALUES ($1, 'Orphan', 'A', 'draft', NOW())`, orphanTest)
	exec(`INSERT INTO competitors (competitor_name, domain) VALUES ('Example', 'watched.example')`)
	users := text(`SELECT COUNT(*) FROM users`)

	verify := func() {
		t.Helper()
		home := func(user string) string {
			return text(`SELECT string_agg(m.organization_id::text, ',') FROM organization_members m WHERE m.user_id = $1`, user)
		}
		if home(named) == demoOrganization || home(named) == "" || home(named) == home(unnamed) {
			t.Errorf("users without a membership must get one organization each: %q and %q", home(named), home(unnamed))
		}
		for user, want := range map[string]string{named: "Reader One", unnamed: "My organization"} {
			if got := text(`SELECT o.name FROM organizations o JOIN organization_members m ON m.organization_id = o.id WHERE m.user_id = $1 AND m.role = 'owner'`, user); got != want {
				t.Errorf("organization name: got %q, want %q", got, want)
			}
		}
		if home(member) != demoOrganization || home(removed) != demoOrganization {
			t.Error("existing memberships must stay as they are, also a deactivated one")
		}
		for name, check := range map[string][2]string{
			"campaign":                  {text(`SELECT organization_id FROM campaigns WHERE id = $1`, campaign), demoOrganization},
			"campaign without an owner": {text(`SELECT organization_id FROM campaigns WHERE id = $1`, orphanCampaign), demoOrganization},
			"A/B test":                  {text(`SELECT organization_id FROM ab_tests WHERE id = $1`, ownTest), home(named)},
			"A/B test of a mover":       {text(`SELECT organization_id FROM ab_tests WHERE id = $1`, movedTest), second},
			"A/B test without a user":   {text(`SELECT organization_id FROM ab_tests WHERE id = $1`, orphanTest), demoOrganization},
			"competitor":                {text(`SELECT organization_id FROM competitors WHERE domain = 'watched.example'`), demoOrganization},
			"number of users":           {text(`SELECT COUNT(*) FROM users`), users},
		} {
			if check[0] != check[1] {
				t.Errorf("%s: got %q, want %q", name, check[0], check[1])
			}
		}
	}

	Apply(t, db, "017_tenant_isolation.up.sql")
	verify()
	organizations := text(`SELECT COUNT(*) FROM organizations`)

	// Down and up again must neither fail nor create second organizations.
	Apply(t, db, "017_tenant_isolation.down.sql")
	Apply(t, db, "017_tenant_isolation.up.sql")
	verify()
	if again := text(`SELECT COUNT(*) FROM organizations`); again != organizations {
		t.Errorf("a second run made more organizations: %s, then %s", organizations, again)
	}
}
