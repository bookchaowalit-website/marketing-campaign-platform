-- Tenant isolation - DOWN
-- The organizations and memberships created by the up migration stay: they may
-- already own data. Restoring the global UNIQUE (domain) fails while two
-- organizations watch the same domain; resolve those rows by hand first.
-- This also forgets which organization a competitor belongs to: a later UP puts
-- them all in the demo organization, so save (id, organization_id) before it.

ALTER TABLE competitors DROP CONSTRAINT IF EXISTS competitors_organization_domain_key;
ALTER TABLE competitors ADD CONSTRAINT competitors_domain_key UNIQUE (domain);
ALTER TABLE competitors DROP COLUMN IF EXISTS organization_id;

DROP INDEX IF EXISTS idx_ab_tests_organization;
ALTER TABLE ab_tests DROP COLUMN IF EXISTS organization_id;

DROP INDEX IF EXISTS idx_organization_members_user;
