DROP TRIGGER IF EXISTS notify_state ON unified_campaignes;
DROP TRIGGER IF EXISTS notify_state ON social_posts;
DROP TRIGGER IF EXISTS notify_state ON social_publish_posts;
DROP TRIGGER IF EXISTS notify_state ON sms_campaigns;
DROP TRIGGER IF EXISTS notify_state ON email_campaigns;
DROP FUNCTION IF EXISTS notify_campaign_state();
DROP TABLE IF EXISTS notifications;
