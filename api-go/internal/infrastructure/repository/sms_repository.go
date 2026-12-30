package repository

import (
	"context"
	"database/sql"
	"errors"
	"encoding/json"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/bookmarketing/marketing-saas/api-go/internal/infrastructure/tenant"
	"github.com/google/uuid"
)

// ===========================
// SMS LIST REPOSITORY
// ===========================

type smsListRepository struct {
	db *sql.DB
}

func NewSMSListRepository(db *sql.DB) domain.SMSListRepository {
	return &smsListRepository{db: db}
}

func (r *smsListRepository) Create(l *domain.SMSList) error {
	query := `
		INSERT INTO sms_lists (id, org_id, name, description, subscriber_count, status)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	now := time.Now()
	l.ID = uuid.New().String()
	l.CreatedAt = now
	l.UpdatedAt = now

	_, err := r.db.Exec(query, l.ID, l.OrganizationID, l.Name, l.Description, l.SubscriberCount, l.Status)
	return err
}

func (r *smsListRepository) GetByID(orgID, id string) (*domain.SMSList, error) {
	query := `
		SELECT id, org_id, name, COALESCE(description, ''), subscriber_count, status, created_at, updated_at
		FROM sms_lists WHERE id = $1 AND org_id = $2
	`
	l := &domain.SMSList{}
	err := r.db.QueryRow(query, id, orgID).Scan(
		&l.ID, &l.OrganizationID, &l.Name, &l.Description, &l.SubscriberCount,
		&l.Status, &l.CreatedAt, &l.UpdatedAt,
	)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	return l, nil
}

func (r *smsListRepository) ListByOrg(orgID string) ([]*domain.SMSList, error) {
	query := `
		SELECT id, org_id, name, COALESCE(description, ''), subscriber_count, status, created_at, updated_at
		FROM sms_lists WHERE org_id = $1 ORDER BY created_at DESC
	`
	rows, err := r.db.Query(query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lists []*domain.SMSList
	for rows.Next() {
		l := &domain.SMSList{}
		err := rows.Scan(
			&l.ID, &l.OrganizationID, &l.Name, &l.Description, &l.SubscriberCount,
			&l.Status, &l.CreatedAt, &l.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		lists = append(lists, l)
	}
	return lists, nil
}

func (r *smsListRepository) Update(l *domain.SMSList) error {
	query := `
		UPDATE sms_lists SET name=$1, description=$2, subscriber_count=$3, status=$4, updated_at=$5 WHERE id=$6 AND org_id=$7
	`
	l.UpdatedAt = time.Now()
	result, err := r.db.Exec(query, l.Name, l.Description, l.SubscriberCount, l.Status, l.UpdatedAt, l.ID, l.OrganizationID)
	return tenant.Affected(result, err)
}

func (r *smsListRepository) Delete(orgID, id string) error {
	return tenant.Affected(r.db.Exec(`DELETE FROM sms_lists WHERE id = $1 AND org_id = $2`, id, orgID))
}

func (r *smsListRepository) UpdateSubscriberCount(orgID, id string, count int) error {
	return tenant.Affected(r.db.Exec(`UPDATE sms_lists SET subscriber_count = $1, updated_at = NOW() WHERE id = $2 AND org_id = $3`, count, id, orgID))
}

// ===========================
// SMS SUBSCRIBER REPOSITORY
// ===========================

type smsSubscriberRepository struct {
	db *sql.DB
}

func NewSMSSubscriberRepository(db *sql.DB) domain.SMSSubscriberRepository {
	return &smsSubscriberRepository{db: db}
}

func (r *smsSubscriberRepository) Create(s *domain.SMSSubscriber) error {
	if s.ListID != nil {
		if err := tenant.RequireOwned(context.Background(), r.db, tenant.SMSLists, s.OrganizationID, *s.ListID); err != nil {
			return err
		}
	}

	query := `
		INSERT INTO sms_subscribers (id, org_id, list_id, phone, first_name, last_name, custom_fields, status, subscribed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	now := time.Now()
	s.ID = uuid.New().String()
	s.SubscribedAt = now
	s.CreatedAt = now
	s.UpdatedAt = now

	var customFieldsJSON []byte
	if s.CustomFields != nil {
		customFieldsJSON, _ = json.Marshal(s.CustomFields)
	}

	_, err := r.db.Exec(query, s.ID, s.OrganizationID, s.ListID, s.Phone, s.FirstName,
		s.LastName, customFieldsJSON, s.Status, s.SubscribedAt)
	return err
}

func (r *smsSubscriberRepository) GetByID(orgID, id string) (*domain.SMSSubscriber, error) {
	query := `
		SELECT id, org_id, list_id, phone, COALESCE(first_name, ''), COALESCE(last_name, ''), custom_fields, status,
			subscribed_at, opted_out_at, COALESCE(opt_out_reason, ''), created_at, updated_at
		FROM sms_subscribers WHERE id = $1 AND org_id = $2
	`
	s := &domain.SMSSubscriber{}
	var customFieldsRaw []byte
	err := r.db.QueryRow(query, id, orgID).Scan(
		&s.ID, &s.OrganizationID, &s.ListID, &s.Phone, &s.FirstName, &s.LastName,
		&customFieldsRaw, &s.Status, &s.SubscribedAt, &s.OptedOutAt, &s.OptOutReason,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	if len(customFieldsRaw) > 0 {
		json.Unmarshal(customFieldsRaw, &s.CustomFields)
	}
	return s, nil
}

func (r *smsSubscriberRepository) GetByPhone(orgID, phone string) (*domain.SMSSubscriber, error) {
	query := `
		SELECT id, org_id, list_id, phone, COALESCE(first_name, ''), COALESCE(last_name, ''), custom_fields, status,
			subscribed_at, opted_out_at, COALESCE(opt_out_reason, ''), created_at, updated_at
		FROM sms_subscribers WHERE org_id = $1 AND phone = $2
	`
	s := &domain.SMSSubscriber{}
	var customFieldsRaw []byte
	err := r.db.QueryRow(query, orgID, phone).Scan(
		&s.ID, &s.OrganizationID, &s.ListID, &s.Phone, &s.FirstName, &s.LastName,
		&customFieldsRaw, &s.Status, &s.SubscribedAt, &s.OptedOutAt, &s.OptOutReason,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if len(customFieldsRaw) > 0 {
		json.Unmarshal(customFieldsRaw, &s.CustomFields)
	}
	return s, nil
}

func (r *smsSubscriberRepository) ListByOrg(orgID, status string, limit, offset int) ([]*domain.SMSSubscriber, int, error) {
	countQuery := `SELECT COUNT(*) FROM sms_subscribers WHERE org_id = $1`
	args := []interface{}{orgID}
	argIdx := 2

	if status != "" {
		countQuery += ` AND status = $` + itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	var total int
	if err := r.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, org_id, list_id, phone, COALESCE(first_name, ''), COALESCE(last_name, ''), status, subscribed_at, created_at
		FROM sms_subscribers WHERE org_id = $1`
	if status != "" {
		query += ` AND status = $2`
	}
	query += ` ORDER BY created_at DESC LIMIT $` + itoa(argIdx) + ` OFFSET $` + itoa(argIdx+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var subscribers []*domain.SMSSubscriber
	for rows.Next() {
		s := &domain.SMSSubscriber{}
		err := rows.Scan(
			&s.ID, &s.OrganizationID, &s.ListID, &s.Phone, &s.FirstName, &s.LastName,
			&s.Status, &s.SubscribedAt, &s.CreatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		subscribers = append(subscribers, s)
	}
	return subscribers, total, nil
}

func (r *smsSubscriberRepository) ListByList(orgID, listID string, status string, limit, offset int) ([]*domain.SMSSubscriber, int, error) {
	countQuery := `SELECT COUNT(*) FROM sms_subscribers WHERE list_id = $1 AND org_id = $2`
	args := []interface{}{listID, orgID}
	argIdx := 3

	if status != "" {
		countQuery += ` AND status = $` + itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	var total int
	if err := r.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, org_id, list_id, phone, COALESCE(first_name, ''), COALESCE(last_name, ''), status, subscribed_at, created_at
		FROM sms_subscribers WHERE list_id = $1 AND org_id = $2`
	if status != "" {
		query += ` AND status = $3`
	}
	query += ` ORDER BY created_at DESC LIMIT $` + itoa(argIdx) + ` OFFSET $` + itoa(argIdx+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var subscribers []*domain.SMSSubscriber
	for rows.Next() {
		s := &domain.SMSSubscriber{}
		err := rows.Scan(
			&s.ID, &s.OrganizationID, &s.ListID, &s.Phone, &s.FirstName, &s.LastName,
			&s.Status, &s.SubscribedAt, &s.CreatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		subscribers = append(subscribers, s)
	}
	return subscribers, total, nil
}

func (r *smsSubscriberRepository) Update(s *domain.SMSSubscriber) error {
	query := `
		UPDATE sms_subscribers SET phone=$1, first_name=$2, last_name=$3, status=$4, updated_at=$5 WHERE id=$6 AND org_id=$7
	`
	s.UpdatedAt = time.Now()
	result, err := r.db.Exec(query, s.Phone, s.FirstName, s.LastName, s.Status, s.UpdatedAt, s.ID, s.OrganizationID)
	return tenant.Affected(result, err)
}

func (r *smsSubscriberRepository) Delete(orgID, id string) error {
	return tenant.Affected(r.db.Exec(`DELETE FROM sms_subscribers WHERE id = $1 AND org_id = $2`, id, orgID))
}

func (r *smsSubscriberRepository) OptOut(orgID, id string, reason string) error {
	now := time.Now()
	result, err := r.db.Exec(`
		UPDATE sms_subscribers SET status='opted_out', opted_out_at=$1, opt_out_reason=$2, updated_at=$3 WHERE id=$4 AND org_id=$5
	`, now, reason, now, id, orgID)
	return tenant.Affected(result, err)
}

func (r *smsSubscriberRepository) OptOutCode(orgID, id, fresh string) (string, error) {
	var code string
	err := r.db.QueryRow(`
		UPDATE sms_subscribers SET opt_out_code = COALESCE(opt_out_code, $3)
		WHERE id = $1 AND org_id = $2 AND status = 'active' RETURNING opt_out_code
	`, id, orgID, fresh).Scan(&code)
	return code, tenant.NotFound(err)
}

func (r *smsSubscriberRepository) OptedOutByCode(ctx context.Context, code string) (bool, error) {
	var out bool
	err := r.db.QueryRowContext(ctx, `SELECT status = 'opted_out' FROM sms_subscribers WHERE opt_out_code = $1`, code).Scan(&out)
	return out, tenant.NotFound(err)
}

// OptOutByCode counts a person once, on the list and on the campaign that was last sent to them.
func (r *smsSubscriberRepository) OptOutByCode(ctx context.Context, code string) error {
	_, err := r.db.ExecContext(ctx, `
		WITH person AS (
			UPDATE sms_subscribers SET status = 'opted_out', opted_out_at = NOW(), opt_out_reason = 'link in a message', updated_at = NOW()
			WHERE opt_out_code = $1 AND status <> 'opted_out' RETURNING id, list_id
		), list AS (
			UPDATE sms_lists SET subscriber_count = GREATEST(subscriber_count - 1, 0), updated_at = NOW()
			WHERE id = (SELECT list_id FROM person)
		)
		UPDATE sms_campaigns SET opt_out_count = COALESCE(opt_out_count, 0) + 1 WHERE id = (
			SELECT campaign_id FROM sms_logs WHERE subscriber_id = (SELECT id FROM person) AND status <> 'failed' ORDER BY created_at DESC LIMIT 1)
	`, code)
	return err
}

// ===========================
// SMS CAMPAIGN REPOSITORY
// ===========================

type smsCampaignRepository struct {
	db *sql.DB
}

func NewSMSCampaignRepository(db *sql.DB) domain.SMSCampaignRepository {
	return &smsCampaignRepository{db: db}
}

func (r *smsCampaignRepository) Create(c *domain.SMSCampaign) error {
	if c.ListID != nil {
		if err := tenant.RequireOwned(context.Background(), r.db, tenant.SMSLists, c.OrganizationID, *c.ListID); err != nil {
			return err
		}
	}

	query := `
		INSERT INTO sms_campaigns (id, org_id, list_id, name, message_template, status, scheduled_at, planned_budget)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	now := time.Now()
	c.ID = uuid.New().String()
	c.CreatedAt = now
	c.UpdatedAt = now

	_, err := r.db.Exec(query, c.ID, c.OrganizationID, c.ListID, c.Name,
		c.MessageTemplate, c.Status, c.ScheduledAt, c.PlannedBudget)
	return err
}

func (r *smsCampaignRepository) GetByID(orgID, id string) (*domain.SMSCampaign, error) {
	query := `
		SELECT ` + smsCampaignColumns + ` FROM sms_campaigns c WHERE c.id = $1 AND c.org_id = $2
	`
	c := &domain.SMSCampaign{}
	err := r.db.QueryRow(query, id, orgID).Scan(smsCampaignFields(c)...)
	if err != nil {
		return nil, tenant.NotFound(err)
	}
	return c, nil
}

func (r *smsCampaignRepository) ListByOrg(orgID, status string, limit, offset int) ([]*domain.SMSCampaign, int, error) {
	var total int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM sms_campaigns WHERE org_id = $1 AND ($2::text = '' OR status = $2::text)`, orgID, status).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(`
		SELECT `+smsCampaignColumns+` FROM sms_campaigns c
		WHERE c.org_id = $1 AND ($2::text = '' OR c.status = $2::text)
		ORDER BY c.created_at DESC LIMIT $3 OFFSET $4
	`, orgID, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var campaigns []*domain.SMSCampaign
	for rows.Next() {
		c := &domain.SMSCampaign{}
		if err := rows.Scan(smsCampaignFields(c)...); err != nil {
			return nil, 0, err
		}
		campaigns = append(campaigns, c)
	}
	return campaigns, total, nil
}

// smsCampaignColumns reads the row "c" in the order of smsCampaignFields.
const smsCampaignColumns = `c.id, c.org_id, c.list_id, c.name, c.message_template, c.status, c.scheduled_at, c.sent_at,
	c.sent_count, c.delivered_count, c.failed_count, c.opt_out_count, c.cost, c.planned_budget, c.created_at, c.updated_at,
	(SELECT COUNT(*) FROM sms_logs l WHERE l.campaign_id = c.id AND l.status = 'pending' AND c.status <> 'sending'),
	c.submitted_by, c.submitted_at, c.approved_by, COALESCE((SELECT u.full_name FROM users u WHERE u.id = c.approved_by), ''),
	c.approved_at, c.rejected_by, c.rejected_at, COALESCE(c.rejection_reason, '')`

func smsCampaignFields(c *domain.SMSCampaign) []any {
	return []any{&c.ID, &c.OrganizationID, &c.ListID, &c.Name, &c.MessageTemplate, &c.Status, &c.ScheduledAt, &c.SentAt,
		&c.SentCount, &c.DeliveredCount, &c.FailedCount, &c.OptOutCount, &c.Cost, &c.PlannedBudget, &c.CreatedAt, &c.UpdatedAt, &c.UnknownCount,
		&c.SubmittedBy, &c.SubmittedAt, &c.ApprovedBy, &c.ApprovedByName, &c.ApprovedAt, &c.RejectedBy, &c.RejectedAt, &c.RejectionReason}
}

func (r *smsCampaignRepository) UpdateContent(c *domain.SMSCampaign) error {
	if c.ListID != nil {
		if err := tenant.RequireOwned(context.Background(), r.db, tenant.SMSLists, c.OrganizationID, *c.ListID); err != nil {
			return err
		}
	}
	err := tenant.Affected(r.db.Exec(`
		UPDATE sms_campaigns SET name = $3, message_template = $4, list_id = $5, scheduled_at = $6, planned_budget = $7, updated_at = NOW()
		WHERE id = $1 AND org_id = $2 AND status NOT IN ('sending', 'sent', 'cancelled')
	`, c.ID, c.OrganizationID, c.Name, c.MessageTemplate, c.ListID, c.ScheduledAt, c.PlannedBudget))
	return r.explain(err, c.OrganizationID, c.ID, domain.ErrWrongState)
}

func (r *smsCampaignRepository) StartSending(orgID, id string) (*domain.SMSCampaign, error) {
	c := &domain.SMSCampaign{}
	err := r.db.QueryRow(`
		UPDATE sms_campaigns c SET status = 'sending', sent_at = NOW(), updated_at = NOW()
		WHERE c.id = $1 AND c.org_id = $2 AND c.status = 'approved'
		RETURNING `+smsCampaignColumns, id, orgID).Scan(smsCampaignFields(c)...)
	if err != nil {
		return nil, r.explain(tenant.NotFound(err), orgID, id, domain.ErrNotApproved)
	}
	return c, nil
}

// explain tells a campaign in the wrong state from one that does not exist.
func (r *smsCampaignRepository) explain(err error, orgID, id string, wrongState error) error {
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if missing := tenant.RequireOwned(context.Background(), r.db, tenant.SMSCampaigns, orgID, id); missing != nil {
		return missing
	}
	return wrongState
}

func (r *smsCampaignRepository) Update(c *domain.SMSCampaign) error {
	query := `
		UPDATE sms_campaigns SET name=$1, message_template=$2, status=$3, scheduled_at=$4,
			sent_at=$5, sent_count=$6, delivered_count=$7, failed_count=$8,
			opt_out_count=$9, cost=$10, updated_at=$11 WHERE id=$12 AND org_id=$13
	`
	c.UpdatedAt = time.Now()
	result, err := r.db.Exec(query, c.Name, c.MessageTemplate, c.Status, c.ScheduledAt,
		c.SentAt, c.SentCount, c.DeliveredCount, c.FailedCount, c.OptOutCount,
		c.Cost, c.UpdatedAt, c.ID, c.OrganizationID)
	return tenant.Affected(result, err)
}

func (r *smsCampaignRepository) Delete(orgID, id string) error {
	return tenant.Affected(r.db.Exec(`DELETE FROM sms_campaigns WHERE id = $1 AND org_id = $2`, id, orgID))
}

func (r *smsCampaignRepository) UpdateStatus(orgID, id, status string) error {
	now := time.Now()
	query := `UPDATE sms_campaigns SET status=$1, updated_at=$2 WHERE id=$3 AND org_id=$4`
	if status == "sending" {
		query = `UPDATE sms_campaigns SET status=$1, sent_at=$2, updated_at=$3 WHERE id=$4 AND org_id=$5`
		return tenant.Affected(r.db.Exec(query, status, now, now, id, orgID))
	}
	return tenant.Affected(r.db.Exec(query, status, now, id, orgID))
}

func (r *smsCampaignRepository) UpdateSendStats(orgID, id string, sentCount, deliveredCount, failedCount int, cost float64) error {
	// "failed" can be sent again, so it is only for a campaign of which nothing
	// went out: a message that is still "pending" may have.
	result, err := r.db.Exec(`
		UPDATE sms_campaigns SET sent_count=$1, delivered_count=$2, failed_count=$3, cost=$4, updated_at=NOW(),
			status = CASE WHEN $1::int > 0 OR EXISTS (SELECT 1 FROM sms_logs l WHERE l.campaign_id = sms_campaigns.id AND l.status = 'pending')
				THEN 'sent' ELSE 'failed' END
		WHERE id=$5 AND org_id=$6
	`, sentCount, deliveredCount, failedCount, cost, id, orgID)
	return tenant.Affected(result, err)
}

// ===========================
// SMS LOG REPOSITORY
// ===========================

type smsLogRepository struct {
	db *sql.DB
}

func NewSMSLogRepository(db *sql.DB) domain.SMSLogRepository {
	return &smsLogRepository{db: db}
}

func (r *smsLogRepository) Create(l *domain.SMSLog) error {
	query := `
		INSERT INTO sms_logs (id, campaign_id, subscriber_id, phone, status)
		VALUES ($1, $2, $3, $4, $5)
	`
	l.ID = uuid.New().String()
	l.CreatedAt = time.Now()
	_, err := r.db.Exec(query, l.ID, l.CampaignID, l.SubscriberID, l.Phone, l.Status)
	return err
}

func (r *smsLogRepository) GetByID(id string) (*domain.SMSLog, error) {
	query := `
		SELECT id, campaign_id, subscriber_id, phone, status, message_sid, sent_at,
			delivered_at, error_message, cost, created_at
		FROM sms_logs WHERE id = $1
	`
	l := &domain.SMSLog{}
	err := r.db.QueryRow(query, id).Scan(
		&l.ID, &l.CampaignID, &l.SubscriberID, &l.Phone, &l.Status,
		&l.MessageSID, &l.SentAt, &l.DeliveredAt, &l.ErrorMessage, &l.Cost, &l.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (r *smsLogRepository) ListByCampaign(campaignID string) ([]*domain.SMSLog, error) {
	query := `
		SELECT id, campaign_id, subscriber_id, phone, status, message_sid, sent_at,
			delivered_at, error_message, cost, created_at
		FROM sms_logs WHERE campaign_id = $1 ORDER BY created_at DESC
	`
	rows, err := r.db.Query(query, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*domain.SMSLog
	for rows.Next() {
		l := &domain.SMSLog{}
		err := rows.Scan(
			&l.ID, &l.CampaignID, &l.SubscriberID, &l.Phone, &l.Status,
			&l.MessageSID, &l.SentAt, &l.DeliveredAt, &l.ErrorMessage, &l.Cost, &l.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, nil
}

func (r *smsLogRepository) ListBySubscriber(subscriberID string, limit, offset int) ([]*domain.SMSLog, int, error) {
	countQuery := `SELECT COUNT(*) FROM sms_logs WHERE subscriber_id = $1`
	var total int
	if err := r.db.QueryRow(countQuery, subscriberID).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, campaign_id, subscriber_id, phone, status, message_sid, sent_at,
			delivered_at, error_message, cost, created_at
		FROM sms_logs WHERE subscriber_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3
	`
	rows, err := r.db.Query(query, subscriberID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var logs []*domain.SMSLog
	for rows.Next() {
		l := &domain.SMSLog{}
		err := rows.Scan(
			&l.ID, &l.CampaignID, &l.SubscriberID, &l.Phone, &l.Status,
			&l.MessageSID, &l.SentAt, &l.DeliveredAt, &l.ErrorMessage, &l.Cost, &l.CreatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		logs = append(logs, l)
	}
	return logs, total, nil
}

func (r *smsLogRepository) UpdateStatus(id, status string, messageSID string, errMsg string) error {
	now := time.Now()
	query := `
		UPDATE sms_logs SET status=$1, message_sid=$2, error_message=$3
	`
	args := []interface{}{status, messageSID, errMsg}
	argIdx := 4

	if status == "sent" || status == "delivered" {
		query += `, sent_at=$` + itoa(argIdx)
		args = append(args, now)
		argIdx++
	}
	if status == "delivered" {
		query += `, delivered_at=$` + itoa(argIdx)
		args = append(args, now)
		argIdx++
	}

	query += ` WHERE id=$` + itoa(argIdx)
	args = append(args, id)

	_, err := r.db.Exec(query, args...)
	return err
}
