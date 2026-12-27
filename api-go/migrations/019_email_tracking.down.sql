ALTER TABLE email_sends
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS complained_at;
