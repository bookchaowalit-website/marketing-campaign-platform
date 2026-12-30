-- The last part of the link in every SMS with which a person stops the messages.
ALTER TABLE sms_subscribers ADD COLUMN IF NOT EXISTS opt_out_code VARCHAR(32);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sms_subscribers_opt_out_code ON sms_subscribers (opt_out_code);
