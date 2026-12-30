-- The people stay unsubscribed in email_subscribers; only the separate list goes.
DROP TRIGGER IF EXISTS remember_email_suppression ON email_subscribers;
DROP FUNCTION IF EXISTS remember_email_suppression();
DROP INDEX IF EXISTS idx_email_subscribers_org_lower_email;
DROP TABLE IF EXISTS email_suppressions;
