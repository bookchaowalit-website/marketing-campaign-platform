-- Migration 001 adds an admin whose password is written in this public repository.
-- Disable it wherever that password was never changed.
UPDATE users SET is_active = FALSE, password_hash = 'disabled'
WHERE email = 'admin@marketing.com'
  AND password_hash = (SELECT '$2a$10$' || 'N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.iW8jY9D6aV3xV9xKCe');
