package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
)

// Notification tells one person what happened to a campaign. The database
// writes it together with the change (migration 023).
type Notification struct {
	ID        string     `json:"id"`
	Type      string     `json:"type"`
	Title     string     `json:"title"`
	Message   string     `json:"message"`
	Link      string     `json:"link"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// NotificationService reads the notifications of one person in one organization.
type NotificationService struct{ db *sql.DB }

// NewNotificationService creates the service.
func NewNotificationService(db *sql.DB) *NotificationService { return &NotificationService{db: db} }

const newestNotifications = 50

// List returns the newest notifications.
func (s *NotificationService) List(ctx context.Context, orgID, userID string) ([]Notification, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, type, title, message, link, read_at, created_at FROM notifications
		WHERE organization_id = $1 AND user_id = $2 ORDER BY created_at DESC, id LIMIT $3
	`, orgID, userID, newestNotifications)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Type, &n.Title, &n.Message, &n.Link, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, rows.Err()
}

// UnreadCount counts all unread ones, also those that List leaves out.
func (s *NotificationService) UnreadCount(ctx context.Context, orgID, userID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM notifications WHERE organization_id = $1 AND user_id = $2 AND read_at IS NULL
	`, orgID, userID).Scan(&count)
	return count, err
}

// MarkRead marks one as read. The first time stays when it is called again.
func (s *NotificationService) MarkRead(ctx context.Context, orgID, userID, id string) error {
	return tenant.Affected(s.db.ExecContext(ctx, `
		UPDATE notifications SET read_at = COALESCE(read_at, NOW()) WHERE id = $1 AND organization_id = $2 AND user_id = $3
	`, id, orgID, userID))
}

// MarkAllRead marks everything as read.
func (s *NotificationService) MarkAllRead(ctx context.Context, orgID, userID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE notifications SET read_at = NOW() WHERE organization_id = $1 AND user_id = $2 AND read_at IS NULL
	`, orgID, userID)
	return err
}
