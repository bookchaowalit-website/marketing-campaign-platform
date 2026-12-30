-- One row per person who should know that a campaign, post or plan waits for an
-- approval, was approved or rejected, went out or failed. A trigger writes it
-- with the change itself, so no way of sending can forget it.

CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type VARCHAR(30) NOT NULL CHECK (type IN ('approval_requested', 'approved', 'rejected', 'sent', 'failed')),
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    link TEXT NOT NULL CHECK (link LIKE '/%' AND link NOT LIKE '//%'),
    read_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_notifications_person ON notifications (user_id, organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_unread ON notifications (user_id, organization_id) WHERE read_at IS NULL;

-- Arguments: the column with the state, the column with the person who asks, what
-- the row is called, and the page that shows it.
CREATE OR REPLACE FUNCTION notify_campaign_state() RETURNS TRIGGER AS $$
DECLARE
    item JSONB := to_jsonb(NEW);
    state TEXT := item ->> TG_ARGV[0];
    organization UUID := COALESCE(item ->> 'organization_id', item ->> 'org_id')::uuid;
    requester UUID := (item ->> TG_ARGV[1])::uuid;
    event TEXT;
    people UUID[];
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF state IS NOT DISTINCT FROM to_jsonb(OLD) ->> TG_ARGV[0] THEN
            RETURN NULL;
        END IF;
    END IF;
    event := CASE state
        WHEN 'awaiting_approval' THEN 'approval_requested'
        WHEN 'pending' THEN 'approval_requested'
        WHEN 'approved' THEN 'approved'
        WHEN 'rejected' THEN 'rejected'
        WHEN 'sent' THEN 'sent'
        WHEN 'published' THEN 'sent'
        WHEN 'failed' THEN 'failed'
    END;
    IF event IS NULL THEN
        RETURN NULL;
    END IF;

    IF event = 'approval_requested' THEN
        -- Everybody who may approve, but the requester only when there is nobody else.
        SELECT array_agg(user_id) INTO people FROM organization_members
        WHERE organization_id = organization AND is_active AND role IN ('owner', 'admin') AND user_id IS DISTINCT FROM requester;
        people := COALESCE(people, ARRAY[requester]);
    ELSIF event IN ('approved', 'rejected') THEN
        people := ARRAY[requester];
    ELSE
        people := ARRAY[requester, (item ->> 'approved_by')::uuid];
    END IF;

    INSERT INTO notifications (organization_id, user_id, type, title, message, link)
    SELECT organization, m.user_id, event,
        TG_ARGV[2] || CASE event WHEN 'approval_requested' THEN ' waits for approval' ELSE ' ' || state END,
        COALESCE(NULLIF(item ->> 'name', ''), NULLIF(item ->> 'title', ''), LEFT(item ->> 'content', 100), '')
            || CASE WHEN event = 'rejected' AND item ->> 'rejection_reason' <> '' THEN ': ' || (item ->> 'rejection_reason') ELSE '' END,
        TG_ARGV[3]
    FROM organization_members m
    WHERE m.organization_id = organization AND m.is_active AND m.user_id = ANY(people);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS notify_state ON email_campaigns;
CREATE TRIGGER notify_state AFTER UPDATE ON email_campaigns
    FOR EACH ROW EXECUTE FUNCTION notify_campaign_state('status', 'submitted_by', 'Email campaign', '/email-campaigns');
DROP TRIGGER IF EXISTS notify_state ON sms_campaigns;
CREATE TRIGGER notify_state AFTER UPDATE ON sms_campaigns
    FOR EACH ROW EXECUTE FUNCTION notify_campaign_state('status', 'submitted_by', 'SMS campaign', '/sms');
DROP TRIGGER IF EXISTS notify_state ON social_publish_posts;
CREATE TRIGGER notify_state AFTER UPDATE ON social_publish_posts
    FOR EACH ROW EXECUTE FUNCTION notify_campaign_state('status', 'submitted_by', 'Social post', '/marketing');
DROP TRIGGER IF EXISTS notify_state ON social_posts;
CREATE TRIGGER notify_state AFTER UPDATE ON social_posts
    FOR EACH ROW EXECUTE FUNCTION notify_campaign_state('status', 'submitted_by', 'Social post', '/marketing');
-- A new plan already waits for its approval.
DROP TRIGGER IF EXISTS notify_state ON unified_campaignes;
CREATE TRIGGER notify_state AFTER INSERT OR UPDATE ON unified_campaignes
    FOR EACH ROW EXECUTE FUNCTION notify_campaign_state('approval_status', 'created_by', 'Campaign plan', '/unified-campaigns');
