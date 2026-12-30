-- email_sends has an updated_at trigger (015) but not the column, so every UPDATE
-- of it failed: no send was ever marked as sent, opened or clicked.
ALTER TABLE email_sends
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    ADD COLUMN IF NOT EXISTS complained_at TIMESTAMP WITH TIME ZONE;
