-- This removes the recorded evidence of consent. Export it first if it is needed.
DROP TRIGGER IF EXISTS record_email_consent ON email_subscribers;
DROP TRIGGER IF EXISTS withdraw_email_consent ON email_subscribers;
DROP FUNCTION IF EXISTS record_email_consent();
DROP FUNCTION IF EXISTS withdraw_email_consent();
DROP TABLE IF EXISTS email_consent_events;
ALTER TABLE email_subscribers
    DROP CONSTRAINT IF EXISTS email_subscribers_consent_check,
    DROP COLUMN IF EXISTS consent_recorded_by,
    DROP COLUMN IF EXISTS consent_withdrawn_at,
    DROP COLUMN IF EXISTS consent_at,
    DROP COLUMN IF EXISTS consent_wording_version,
    DROP COLUMN IF EXISTS consent_source,
    DROP COLUMN IF EXISTS consent_state;
