-- A new password ends every access token at once: a token carries the number it
-- was made with, and the APIs compare it on each request.
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 0;
