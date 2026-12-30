-- Links in messages that were already sent stop working.
ALTER TABLE sms_subscribers DROP COLUMN IF EXISTS opt_out_code;
