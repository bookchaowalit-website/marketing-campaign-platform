-- Tenant isolation - UP
-- The organization of a request now comes from organization_members, so every
-- user needs a membership. Nothing is deleted and no existing row moves: data
-- created before this migration stays with the demo organization. The oldest
-- active membership decides, so an operator who wants a user to keep seeing that
-- data points the user's membership at the demo organization.

-- 1. A user with no membership at all gets an organization of their own.
--    A user whose memberships were all deactivated is left alone on purpose.
INSERT INTO organizations (name, slug)
SELECT COALESCE(NULLIF(TRIM(u.full_name), ''), 'My organization'), 'user-' || u.id
FROM users u
WHERE NOT EXISTS (SELECT 1 FROM organization_members m WHERE m.user_id = u.id)
ON CONFLICT (slug) DO NOTHING;

INSERT INTO organization_members (organization_id, user_id, role)
SELECT o.id, u.id, 'owner'
FROM users u
JOIN organizations o ON o.slug = 'user-' || u.id
WHERE NOT EXISTS (SELECT 1 FROM organization_members m WHERE m.user_id = u.id);

CREATE INDEX IF NOT EXISTS idx_organization_members_user ON organization_members(user_id);

-- 2. A/B tests had only an author. They go to the organization that author's
--    requests use: the oldest active membership, else the oldest one.
ALTER TABLE ab_tests
    ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE;

UPDATE ab_tests t
SET organization_id = COALESCE(
    (SELECT m.organization_id FROM organization_members m
     JOIN organizations o ON o.id = m.organization_id
     WHERE m.user_id = t.user_id
     ORDER BY COALESCE(m.is_active AND o.is_active, FALSE) DESC, m.joined_at, m.organization_id LIMIT 1),
    '00000000-0000-0000-0000-000000000001')
WHERE t.organization_id IS NULL;

ALTER TABLE ab_tests ALTER COLUMN organization_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_ab_tests_organization ON ab_tests(organization_id);

-- 3. Competitors were one global list. Two organizations may now watch the
--    same domain.
ALTER TABLE competitors
    ADD COLUMN IF NOT EXISTS organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE;

UPDATE competitors
SET organization_id = '00000000-0000-0000-0000-000000000001'
WHERE organization_id IS NULL;

ALTER TABLE competitors ALTER COLUMN organization_id SET NOT NULL;
ALTER TABLE competitors DROP CONSTRAINT IF EXISTS competitors_domain_key;
ALTER TABLE competitors ADD CONSTRAINT competitors_organization_domain_key UNIQUE (organization_id, domain);

-- 4. Campaigns that predate migration 016 have no organization.
UPDATE campaigns
SET organization_id = '00000000-0000-0000-0000-000000000001'
WHERE organization_id IS NULL;
