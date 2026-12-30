-- Nothing goes out before an owner or admin of the organization approved it:
-- draft -> awaiting_approval -> approved -> sending -> sent, or rejected.
-- The rules that must hold whichever code writes the row live here.

ALTER TABLE email_campaigns DROP CONSTRAINT IF EXISTS email_campaigns_status_check;
ALTER TABLE email_campaigns ADD CONSTRAINT email_campaigns_status_check CHECK (status IN
    ('draft', 'awaiting_approval', 'approved', 'rejected', 'scheduled', 'sending', 'sent', 'failed', 'paused', 'cancelled'));
ALTER TABLE sms_campaigns DROP CONSTRAINT IF EXISTS sms_campaigns_status_check;
ALTER TABLE sms_campaigns ADD CONSTRAINT sms_campaigns_status_check CHECK (status IN
    ('draft', 'awaiting_approval', 'approved', 'rejected', 'scheduled', 'sending', 'sent', 'failed', 'cancelled'));
ALTER TABLE social_publish_posts DROP CONSTRAINT IF EXISTS social_publish_posts_status_check;
ALTER TABLE social_publish_posts ADD CONSTRAINT social_publish_posts_status_check CHECK (status IN
    ('draft', 'awaiting_approval', 'approved', 'rejected', 'scheduled', 'publishing', 'published', 'failed'));
ALTER TABLE social_posts DROP CONSTRAINT IF EXISTS social_posts_status_check;
ALTER TABLE social_posts ADD CONSTRAINT social_posts_status_check CHECK (status IN
    ('draft', 'awaiting_approval', 'approved', 'rejected', 'scheduled', 'publishing', 'published', 'failed', 'deleted'));

-- The planned budget is a note for people. Nothing reads it to spend money.
ALTER TABLE email_campaigns
    ADD COLUMN IF NOT EXISTS utm_content VARCHAR(100),
    ADD COLUMN IF NOT EXISTS planned_budget NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (planned_budget >= 0);
ALTER TABLE sms_campaigns
    ADD COLUMN IF NOT EXISTS planned_budget NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (planned_budget >= 0);

-- Going out needs an approval. An edit of what was approved takes it back. The
-- arguments are the columns that hold the content, the audience, the links and
-- the budget.
CREATE OR REPLACE FUNCTION guard_campaign_approval() RETURNS TRIGGER AS $$
DECLARE
    field TEXT;
    edited BOOLEAN := FALSE;
BEGIN
    IF OLD.status IN ('awaiting_approval', 'approved', 'rejected', 'scheduled') THEN
        FOREACH field IN ARRAY TG_ARGV LOOP
            IF to_jsonb(NEW) -> field IS DISTINCT FROM to_jsonb(OLD) -> field THEN
                edited := TRUE;
            END IF;
        END LOOP;
    END IF;
    -- An approval without an approver is none, for example after the account was deleted.
    IF edited OR (NEW.status = 'approved' AND NEW.approved_by IS NULL) THEN
        NEW.status := 'draft';
        NEW.submitted_by := NULL;
        NEW.submitted_at := NULL;
        NEW.approved_by := NULL;
        NEW.approved_at := NULL;
        NEW.rejected_by := NULL;
        NEW.rejected_at := NULL;
        NEW.rejection_reason := NULL;
    END IF;
    IF NEW.status IS DISTINCT FROM OLD.status AND NEW.approved_at IS NULL
        AND NEW.status IN ('scheduled', 'sending', 'sent', 'publishing', 'published') THEN
        RAISE EXCEPTION '% row % is not approved', TG_TABLE_NAME, NEW.id USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DO $$
DECLARE
    campaign RECORD;
BEGIN
    FOR campaign IN SELECT * FROM (VALUES
        ('email_campaigns', ARRAY['subject', 'preview_text', 'from_name', 'from_email', 'reply_to', 'template_id', 'html_content', 'text_content',
            'schedule_time', 'tracking_enabled', 'utm_source', 'utm_medium', 'utm_campaign', 'utm_content', 'planned_budget']),
        ('sms_campaigns', ARRAY['list_id', 'message_template', 'scheduled_at', 'planned_budget']),
        ('social_publish_posts', ARRAY['account_id', 'platform', 'content', 'media_urls', 'hashtags', 'scheduled_at']),
        ('social_posts', ARRAY['title', 'content', 'media_urls', 'media_type', 'link_url', 'hashtags', 'mentions', 'platform_specific'])
    ) AS t(name, fields) LOOP
        EXECUTE format('ALTER TABLE %I
            ADD COLUMN IF NOT EXISTS submitted_by UUID REFERENCES users(id) ON DELETE SET NULL,
            ADD COLUMN IF NOT EXISTS submitted_at TIMESTAMP WITH TIME ZONE,
            ADD COLUMN IF NOT EXISTS approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
            ADD COLUMN IF NOT EXISTS approved_at TIMESTAMP WITH TIME ZONE,
            ADD COLUMN IF NOT EXISTS rejected_by UUID REFERENCES users(id) ON DELETE SET NULL,
            ADD COLUMN IF NOT EXISTS rejected_at TIMESTAMP WITH TIME ZONE,
            ADD COLUMN IF NOT EXISTS rejection_reason TEXT', campaign.name);
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT IF EXISTS %I', campaign.name, campaign.name || '_approval_check');
        EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I CHECK (status <> ''approved'' OR (approved_by IS NOT NULL AND approved_at IS NOT NULL))',
            campaign.name, campaign.name || '_approval_check');
        EXECUTE format('DROP TRIGGER IF EXISTS guard_approval ON %I', campaign.name);
        EXECUTE format('CREATE TRIGGER guard_approval BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION guard_campaign_approval(%s)',
            campaign.name, (SELECT string_agg(quote_literal(f), ', ') FROM unnest(campaign.fields) f));
    END LOOP;
END;
$$;

-- The lists of a campaign are its audience.
CREATE OR REPLACE FUNCTION reset_approval_on_audience() RETURNS TRIGGER AS $$
BEGIN
    UPDATE email_campaigns
    SET status = 'draft', submitted_by = NULL, submitted_at = NULL, approved_by = NULL, approved_at = NULL,
        rejected_by = NULL, rejected_at = NULL, rejection_reason = NULL
    WHERE status IN ('awaiting_approval', 'approved', 'rejected', 'scheduled')
        AND id IN (CASE WHEN TG_OP <> 'INSERT' THEN OLD.campaign_id END, CASE WHEN TG_OP <> 'DELETE' THEN NEW.campaign_id END);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS reset_approval ON email_campaign_lists;
CREATE TRIGGER reset_approval AFTER INSERT OR UPDATE OR DELETE ON email_campaign_lists
    FOR EACH ROW EXECUTE FUNCTION reset_approval_on_audience();
