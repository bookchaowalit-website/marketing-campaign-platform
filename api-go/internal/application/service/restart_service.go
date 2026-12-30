package service

import (
	"context"
	"database/sql"
	"log"
	"time"
)

// latestPost is how late a planned post may still go out by itself.
const latestPost = time.Hour

// RecoverAfterRestart settles what the last run of the server left half done, so
// nothing stays "sending" for ever. It sends nothing itself, and it must run
// before the server takes requests. It assumes one API server, as the production
// stack has.
func RecoverAfterRestart(ctx context.Context, db *sql.DB) error {
	for _, query := range []string{
		// Sending again after a new approval skips everybody whose mail was started.
		`UPDATE email_campaigns c SET status = 'failed', updated_at = NOW(),
			sent_count = (SELECT COUNT(*) FROM email_sends s WHERE s.campaign_id = c.id AND s.sent_at IS NOT NULL)
		WHERE c.status = 'sending'`,
		// A text message has no such check. Once one may have gone out, the campaign
		// is finished, so nobody gets it twice: sent, or cancelled when it was never
		// approved (a row from before approvals), which the database does not let be sent.
		`UPDATE sms_campaigns c SET updated_at = NOW(),
			sent_count = (SELECT COUNT(*) FROM sms_logs l WHERE l.campaign_id = c.id AND l.status = 'sent'),
			failed_count = (SELECT COUNT(*) FROM sms_logs l WHERE l.campaign_id = c.id AND l.status = 'failed'),
			status = CASE
				WHEN NOT EXISTS (SELECT 1 FROM sms_logs l WHERE l.campaign_id = c.id AND l.status <> 'failed') THEN 'failed'
				WHEN c.approved_at IS NULL THEN 'cancelled'
				ELSE 'sent' END
		WHERE c.status = 'sending'`,
		`UPDATE social_publish_posts SET status = 'failed', updated_at = NOW(),
			error_msg = 'The server stopped while this was being published. Look at the platform before you try again.'
		WHERE status = 'publishing'`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

// ResumeTimers plans the approved posts again: a timer does not survive a
// restart. What is long overdue waits for a person, for it may be out of date.
func (s *SocialPublishService) ResumeTimers(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE social_publish_posts SET status = 'failed', updated_at = NOW(),
			error_msg = 'The server was not running at the planned time.'
		WHERE status = 'approved' AND scheduled_at < $1
	`, time.Now().Add(-latestPost)); err != nil {
		return err
	}
	// One query for everything a timer needs, so no post can be left out without an error.
	rows, err := s.db.QueryContext(ctx, `SELECT organization_id, id, scheduled_at FROM social_publish_posts WHERE status = 'approved' AND scheduled_at IS NOT NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type planned struct {
		organization, id string
		at               time.Time
	}
	var posts []planned
	for rows.Next() {
		var post planned
		if err := rows.Scan(&post.organization, &post.id, &post.at); err != nil {
			return err
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, post := range posts {
		s.startTimerAt(post.organization, post.id, post.at)
	}
	log.Printf("%d planned posts wait for their time", len(posts))
	return nil
}
