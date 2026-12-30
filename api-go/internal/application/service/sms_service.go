package service

import (
	"context"
	"errors"
	"log"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

type SMSService struct {
	listRepo       domain.SMSListRepository
	subscriberRepo domain.SMSSubscriberRepository
	campaignRepo   domain.SMSCampaignRepository
	logRepo        domain.SMSLogRepository
	twilioClient   *TwilioClient
}

func NewSMSService(
	listRepo domain.SMSListRepository,
	subscriberRepo domain.SMSSubscriberRepository,
	campaignRepo domain.SMSCampaignRepository,
	logRepo domain.SMSLogRepository,
	twilioClient *TwilioClient,
) *SMSService {
	return &SMSService{
		listRepo:       listRepo,
		subscriberRepo: subscriberRepo,
		campaignRepo:   campaignRepo,
		logRepo:        logRepo,
		twilioClient:   twilioClient,
	}
}

// ===========================
// LIST OPERATIONS
// ===========================

func (s *SMSService) CreateList(ctx context.Context, l *domain.SMSList) error {
	l.Status = "active"
	return s.listRepo.Create(l)
}

func (s *SMSService) GetList(ctx context.Context, orgID, id string) (*domain.SMSList, error) {
	return s.listRepo.GetByID(orgID, id)
}

func (s *SMSService) ListLists(ctx context.Context, orgID string) ([]*domain.SMSList, error) {
	return s.listRepo.ListByOrg(orgID)
}

// ===========================
// SUBSCRIBER OPERATIONS
// ===========================

func (s *SMSService) AddSubscriber(ctx context.Context, sub *domain.SMSSubscriber) error {
	if !domain.ValidSubscriberStatuses[sub.Status] {
		sub.Status = "active"
	}
	return s.subscriberRepo.Create(sub)
}

func (s *SMSService) GetSubscriber(ctx context.Context, orgID, id string) (*domain.SMSSubscriber, error) {
	return s.subscriberRepo.GetByID(orgID, id)
}

func (s *SMSService) ListSubscribers(ctx context.Context, orgID, status string, limit, offset int) ([]*domain.SMSSubscriber, int, error) {
	return s.subscriberRepo.ListByOrg(orgID, status, limit, offset)
}

func (s *SMSService) OptOutSubscriber(ctx context.Context, orgID, id, reason string) error {
	sub, err := s.subscriberRepo.GetByID(orgID, id)
	if err != nil {
		return err
	}

	err = s.subscriberRepo.OptOut(orgID, id, reason)
	if err != nil {
		return err
	}

	// Update list subscriber count
	if sub.ListID != nil {
		list, err := s.listRepo.GetByID(orgID, *sub.ListID)
		if err == nil && list.SubscriberCount > 0 {
			s.listRepo.UpdateSubscriberCount(orgID, *sub.ListID, list.SubscriberCount-1)
		}
	}

	return nil
}

// ===========================
// CAMPAIGN OPERATIONS
// ===========================

func (s *SMSService) CreateCampaign(ctx context.Context, c *domain.SMSCampaign) error {
	if err := checkBudget(c.PlannedBudget); err != nil {
		return err
	}
	if err := checkSMSLength(c.MessageTemplate); err != nil {
		return err
	}
	c.Status = "draft"
	return s.campaignRepo.Create(c)
}

// UpdateCampaign changes a campaign that has not gone out. The database returns
// it to draft when the message, the list, the time or the budget changed.
func (s *SMSService) UpdateCampaign(ctx context.Context, c *domain.SMSCampaign) (*domain.SMSCampaign, error) {
	if err := checkBudget(c.PlannedBudget); err != nil {
		return nil, err
	}
	if err := checkSMSLength(c.MessageTemplate); err != nil {
		return nil, err
	}
	if err := s.campaignRepo.UpdateContent(c); err != nil {
		return nil, err
	}
	return s.campaignRepo.GetByID(c.OrganizationID, c.ID)
}

func (s *SMSService) GetCampaign(ctx context.Context, orgID, id string) (*domain.SMSCampaign, error) {
	return s.campaignRepo.GetByID(orgID, id)
}

func (s *SMSService) ListCampaigns(ctx context.Context, orgID, status string, limit, offset int) ([]*domain.SMSCampaign, int, error) {
	return s.campaignRepo.ListByOrg(orgID, status, limit, offset)
}

func (s *SMSService) SendCampaign(ctx context.Context, orgID, id string) error {
	campaign, err := s.campaignRepo.GetByID(orgID, id)
	if err != nil {
		return err
	}

	if campaign.Status != "approved" {
		return domain.ErrNotApproved
	}
	if campaign.ListID == nil {
		return errors.New("campaign must have a list assigned")
	}
	if err := requireProvider(s.twilioClient != nil, "SMS", "SMS_PROVIDER"); err != nil {
		return err
	}

	if err := checkStopLink(s.twilioClient != nil); err != nil {
		return err
	}

	// Only one request gets the campaign, and only while it is still approved.
	// What it returns is what was approved.
	campaign, err = s.campaignRepo.StartSending(orgID, id)
	if err != nil {
		return err
	}
	if campaign.ListID == nil {
		return errors.New("campaign must have a list assigned")
	}

	subscribers, _, err := s.subscriberRepo.ListByList(orgID, *campaign.ListID, "active", 10000, 0)
	if err != nil {
		s.campaignRepo.UpdateStatus(orgID, id, "failed")
		return err
	}

	if len(subscribers) == 0 {
		s.campaignRepo.UpdateStatus(orgID, id, "failed")
		return errors.New("no active subscribers in the list")
	}

	// Send SMS to each subscriber
	sentCount := 0
	failedCount := 0
	totalCost := 0.0
	// A status that is not saved leaves the message "pending", which a restart reads
	// as possibly sent: it is not sent twice, and the loss is logged.
	record := func(logID, status, sid, reason string) {
		if err := s.logRepo.UpdateStatus(logID, status, sid, reason); err != nil {
			log.Printf("SMS campaign %s: the status %q of a message was not saved: %v", id, status, err)
		}
	}

	for _, sub := range subscribers {
		message := replaceTemplateVar(campaign.MessageTemplate, "first_name", sub.FirstName)
		message = replaceTemplateVar(message, "last_name", sub.LastName)
		message, err := s.withStopLink(orgID, sub.ID, message)
		if errors.Is(err, domain.ErrNotFound) {
			continue // left since the list was read
		}
		if err != nil {
			log.Printf("SMS campaign %s: a message was not sent, its stop link was not made: %v", id, err)
			failedCount++
			continue
		}

		logEntry := &domain.SMSLog{
			CampaignID:   id,
			SubscriberID: &sub.ID,
			Phone:        sub.Phone,
			Status:       "pending",
		}

		if err := s.logRepo.Create(logEntry); err != nil {
			failedCount++
			continue
		}

		// Send via Twilio
		if s.twilioClient != nil {
			sid, cost, err := s.twilioClient.SendMessage(sub.Phone, message)
			if err != nil {
				// Twilio may have taken it: "pending" is never sent again.
				if certainlyNotSent(err) {
					record(logEntry.ID, "failed", "", err.Error())
					failedCount++
				} else {
					record(logEntry.ID, "pending", "", "It is not known whether this message went out, so it is not sent again: "+err.Error())
				}
				continue
			}

			record(logEntry.ID, "sent", sid, "")
			sentCount++

			if cost > 0 {
				totalCost += cost
			}
		} else {
			// SMS_PROVIDER=stub: nothing leaves this machine
			record(logEntry.ID, "sent", "stub_"+logEntry.ID, "")
			sentCount++
		}
	}

	// Twilio accepting a message is not delivery, and no delivery reports are read
	// yet, so none is counted as delivered.
	// Update campaign stats (repository computes and persists status itself)
	if err := s.campaignRepo.UpdateSendStats(orgID, id, sentCount, 0, failedCount, totalCost); err != nil {
		return err
	}

	return nil
}

// replaceTemplateVar replaces {{var_name}} with the given value
func replaceTemplateVar(template, varName, value string) string {
	if value == "" {
		return template
	}
	placeholder := "{{" + varName + "}}"
	for i := 0; i < 10; i++ { // Safety limit
		newStr := replaceFirst(template, placeholder, value)
		if newStr == template {
			break
		}
		template = newStr
	}
	return template
}

func replaceFirst(s, old, new string) string {
	idx := indexOf(s, old)
	if idx == -1 {
		return s
	}
	return s[:idx] + new + s[idx+len(old):]
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
