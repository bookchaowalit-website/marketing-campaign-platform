DROP TRIGGER IF EXISTS reset_approval ON email_campaign_lists;
DROP FUNCTION IF EXISTS reset_approval_on_audience();

DO $$
DECLARE
    campaign TEXT;
BEGIN
    FOREACH campaign IN ARRAY ARRAY['email_campaigns', 'sms_campaigns', 'social_publish_posts', 'social_posts'] LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS guard_approval ON %I', campaign);
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT IF EXISTS %I, DROP CONSTRAINT IF EXISTS %I',
            campaign, campaign || '_approval_check', campaign || '_status_check');
        -- The code before 022 sends a draft on one click only, so nothing goes out by itself.
        EXECUTE format('UPDATE %I SET status = ''draft'' WHERE status IN (''awaiting_approval'', ''approved'', ''rejected'')', campaign);
        EXECUTE format('ALTER TABLE %I
            DROP COLUMN IF EXISTS submitted_by, DROP COLUMN IF EXISTS submitted_at,
            DROP COLUMN IF EXISTS approved_by, DROP COLUMN IF EXISTS approved_at,
            DROP COLUMN IF EXISTS rejected_by, DROP COLUMN IF EXISTS rejected_at,
            DROP COLUMN IF EXISTS rejection_reason', campaign);
    END LOOP;
END;
$$;
DROP FUNCTION IF EXISTS guard_campaign_approval();

UPDATE email_campaigns SET status = 'cancelled' WHERE status = 'failed';
UPDATE social_publish_posts SET status = 'failed' WHERE status = 'publishing';

ALTER TABLE email_campaigns ADD CONSTRAINT email_campaigns_status_check CHECK (status IN ('draft', 'scheduled', 'sending', 'sent', 'paused', 'cancelled'));
ALTER TABLE sms_campaigns ADD CONSTRAINT sms_campaigns_status_check CHECK (status IN ('draft', 'scheduled', 'sending', 'sent', 'failed', 'cancelled'));
ALTER TABLE social_publish_posts ADD CONSTRAINT social_publish_posts_status_check CHECK (status IN ('draft', 'scheduled', 'published', 'failed'));
ALTER TABLE social_posts ADD CONSTRAINT social_posts_status_check CHECK (status IN ('draft', 'scheduled', 'publishing', 'published', 'failed', 'deleted'));

ALTER TABLE email_campaigns DROP COLUMN IF EXISTS utm_content, DROP COLUMN IF EXISTS planned_budget;
ALTER TABLE sms_campaigns DROP COLUMN IF EXISTS planned_budget;
