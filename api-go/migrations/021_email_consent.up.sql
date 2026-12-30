-- Who agreed to get marketing mail, how, when and to which wording. A row that
-- exists already says nothing about that, so it starts as 'unknown' and gets no
-- marketing mail until somebody records the consent.
ALTER TABLE email_subscribers
    ADD COLUMN IF NOT EXISTS consent_state VARCHAR(20) NOT NULL DEFAULT 'unknown',
    ADD COLUMN IF NOT EXISTS consent_source VARCHAR(100),
    ADD COLUMN IF NOT EXISTS consent_wording_version VARCHAR(50),
    ADD COLUMN IF NOT EXISTS consent_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN IF NOT EXISTS consent_withdrawn_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN IF NOT EXISTS consent_recorded_by UUID REFERENCES users(id) ON DELETE SET NULL;

ALTER TABLE email_subscribers DROP CONSTRAINT IF EXISTS email_subscribers_consent_check;
ALTER TABLE email_subscribers ADD CONSTRAINT email_subscribers_consent_check CHECK (
    consent_state IN ('unknown', 'granted', 'withdrawn')
    AND (consent_state <> 'granted' OR (
        COALESCE(BTRIM(consent_source), '') <> ''
        AND COALESCE(BTRIM(consent_wording_version), '') <> ''
        AND consent_at IS NOT NULL))
);

-- Every change of the consent, in order. The row above holds only the last one.
CREATE TABLE IF NOT EXISTS email_consent_events (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    organization_id UUID NOT NULL,
    subscriber_id UUID NOT NULL REFERENCES email_subscribers(id) ON DELETE CASCADE,
    state VARCHAR(20) NOT NULL CHECK (state IN ('granted', 'withdrawn')),
    source VARCHAR(100) NOT NULL,
    wording_version VARCHAR(50),
    happened_at TIMESTAMP WITH TIME ZONE NOT NULL,
    recorded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_email_consent_events_subscriber ON email_consent_events (subscriber_id, created_at);

-- Unsubscribing and reporting spam withdraw the consent, whichever way they happen.
CREATE OR REPLACE FUNCTION withdraw_email_consent() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.consent_state <> 'withdrawn' THEN
        NEW.consent_state := 'withdrawn';
        NEW.consent_withdrawn_at := COALESCE(NEW.unsubscribed_at, CURRENT_TIMESTAMP);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION record_email_consent() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.consent_state = 'unknown' THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF (NEW.consent_state, NEW.consent_source, NEW.consent_wording_version, NEW.consent_at)
            IS NOT DISTINCT FROM (OLD.consent_state, OLD.consent_source, OLD.consent_wording_version, OLD.consent_at) THEN
            RETURN NEW;
        END IF;
    END IF;
    IF NEW.consent_state = 'withdrawn' THEN
        INSERT INTO email_consent_events (organization_id, subscriber_id, state, source, wording_version, happened_at)
        VALUES (NEW.organization_id, NEW.id, 'withdrawn', NEW.status, NEW.consent_wording_version, NEW.consent_withdrawn_at);
    ELSE
        INSERT INTO email_consent_events (organization_id, subscriber_id, state, source, wording_version, happened_at, recorded_by)
        VALUES (NEW.organization_id, NEW.id, 'granted', NEW.consent_source, NEW.consent_wording_version, NEW.consent_at, NEW.consent_recorded_by);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS withdraw_email_consent ON email_subscribers;
CREATE TRIGGER withdraw_email_consent
    BEFORE INSERT OR UPDATE ON email_subscribers
    FOR EACH ROW WHEN (NEW.status IN ('unsubscribed', 'complained'))
    EXECUTE FUNCTION withdraw_email_consent();

DROP TRIGGER IF EXISTS record_email_consent ON email_subscribers;
CREATE TRIGGER record_email_consent
    AFTER INSERT OR UPDATE ON email_subscribers
    FOR EACH ROW EXECUTE FUNCTION record_email_consent();

-- People who left before this migration did withdraw; the trigger fills in the rest.
UPDATE email_subscribers SET consent_state = 'withdrawn', consent_withdrawn_at = COALESCE(unsubscribed_at, updated_at, CURRENT_TIMESTAMP)
WHERE status IN ('unsubscribed', 'complained') AND consent_state <> 'withdrawn';
