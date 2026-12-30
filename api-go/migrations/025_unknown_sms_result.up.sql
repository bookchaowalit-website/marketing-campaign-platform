-- As in 023, but an SMS campaign of which no message is confirmed is not announced as sent.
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
        TG_ARGV[2] || CASE event WHEN 'approval_requested' THEN ' waits for approval'
            WHEN 'sent' THEN CASE WHEN TG_TABLE_NAME = 'sms_campaigns' AND (item ->> 'sent_count')::int = 0
                THEN ' ended, but it is not known whether any message went out' ELSE ' ' || state END
            ELSE ' ' || state END,
        COALESCE(NULLIF(item ->> 'name', ''), NULLIF(item ->> 'title', ''), LEFT(item ->> 'content', 100), '')
            || CASE WHEN event = 'rejected' AND item ->> 'rejection_reason' <> '' THEN ': ' || (item ->> 'rejection_reason') ELSE '' END,
        TG_ARGV[3]
    FROM organization_members m
    WHERE m.organization_id = organization AND m.is_active AND m.user_id = ANY(people);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
