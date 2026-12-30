-- Addresses that must never get campaign mail again. They are kept apart from
-- email_subscribers, so importing the same person again, also with other letter
-- case or after the row was removed, does not bring them back.
CREATE TABLE IF NOT EXISTS email_suppressions (
    organization_id UUID NOT NULL,
    email VARCHAR(255) NOT NULL CHECK (email = LOWER(BTRIM(email))),
    reason VARCHAR(20) NOT NULL CHECK (reason IN ('unsubscribed', 'complained')),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (organization_id, email)
);

CREATE INDEX IF NOT EXISTS idx_email_subscribers_org_lower_email ON email_subscribers (organization_id, LOWER(BTRIM(email)));

-- Every way of unsubscribing ends here, also a change made by hand.
CREATE OR REPLACE FUNCTION remember_email_suppression() RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO email_suppressions (organization_id, email, reason)
    VALUES (NEW.organization_id, LOWER(BTRIM(NEW.email)), NEW.status)
    ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS remember_email_suppression ON email_subscribers;
CREATE TRIGGER remember_email_suppression
    AFTER INSERT OR UPDATE OF status ON email_subscribers
    FOR EACH ROW WHEN (NEW.status IN ('unsubscribed', 'complained'))
    EXECUTE FUNCTION remember_email_suppression();

-- Earlier versions wrote a spam complaint only on the mail and left the person active.
UPDATE email_subscribers p SET status = CASE WHEN m.complained THEN 'complained' ELSE 'unsubscribed' END,
    unsubscribed_at = COALESCE(p.unsubscribed_at, m.at)
FROM (
    SELECT subscriber_id, BOOL_OR(complained_at IS NOT NULL OR status = 'complained') AS complained,
        MIN(COALESCE(complained_at, unsubscribed_at, created_at)) AS at
    FROM email_sends
    WHERE complained_at IS NOT NULL OR unsubscribed_at IS NOT NULL OR status IN ('complained', 'unsubscribed')
    GROUP BY subscriber_id
) m
WHERE m.subscriber_id = p.id AND p.status NOT IN ('unsubscribed', 'complained');

INSERT INTO email_suppressions (organization_id, email, reason)
SELECT DISTINCT ON (organization_id, LOWER(BTRIM(email))) organization_id, LOWER(BTRIM(email)), status
FROM email_subscribers
WHERE status IN ('unsubscribed', 'complained')
ORDER BY organization_id, LOWER(BTRIM(email)), status
ON CONFLICT DO NOTHING;
