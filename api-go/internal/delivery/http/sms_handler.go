package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/gin-gonic/gin"
)

type SMSHandler struct {
	smsService *service.SMSService
}

func NewSMSHandler(smsService *service.SMSService) *SMSHandler {
	return &SMSHandler{smsService: smsService}
}

// ===========================
// REQUEST STRUCTS
// ===========================

type CreateSMSListRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

type AddSubscriberRequest struct {
	Phone        string                 `json:"phone" binding:"required"`
	FirstName    string                 `json:"first_name"`
	LastName     string                 `json:"last_name"`
	ListID       *string                `json:"list_id"`
	CustomFields map[string]interface{} `json:"custom_fields"`
}

type CreateSMSCampaignRequest struct {
	Name            string  `json:"name" binding:"required"`
	ListID          *string `json:"list_id"`
	MessageTemplate string  `json:"message_template" binding:"required"`
	ScheduledAt     *string `json:"scheduled_at"`
	PlannedBudget   float64 `json:"planned_budget"`
}

// ===========================
// SMS LIST HANDLERS
// ===========================

// ListSMSLists handles GET /api/v1/sms/lists
func (h *SMSHandler) ListSMSLists(c *gin.Context) {
	orgID := organizationID(c)

	lists, err := h.smsService.ListLists(c.Request.Context(), orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"lists": lists, "total": len(lists)})
}

// CreateSMSList handles POST /api/v1/sms/lists
func (h *SMSHandler) CreateSMSList(c *gin.Context) {
	var req CreateSMSListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	orgID := organizationID(c)

	list := &domain.SMSList{
		OrganizationID: orgID,
		Name:           req.Name,
		Description:    req.Description,
	}

	if err := h.smsService.CreateList(c.Request.Context(), list); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, list)
}

// ===========================
// SMS SUBSCRIBER HANDLERS
// ===========================

// ListSubscribers handles GET /api/v1/sms/subscribers
func (h *SMSHandler) ListSubscribers(c *gin.Context) {
	orgID := organizationID(c)

	status := c.Query("status")
	limit := 50
	offset := 0

	subscribers, total, err := h.smsService.ListSubscribers(c.Request.Context(), orgID, status, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"subscribers": subscribers,
		"total":       total,
		"limit":       limit,
		"offset":      offset,
	})
}

// AddSubscriber handles POST /api/v1/sms/subscribers
func (h *SMSHandler) AddSubscriber(c *gin.Context) {
	var req AddSubscriberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	phone, ok := domain.PhoneNumber(req.Phone)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Write the number with its country code, for example +66 81 234 5678"})
		return
	}
	orgID := organizationID(c)

	subscriber := &domain.SMSSubscriber{
		OrganizationID: orgID,
		Phone:          phone,
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		ListID:         req.ListID,
		CustomFields:   req.CustomFields,
		Status:         "active",
	}

	if err := h.smsService.AddSubscriber(c.Request.Context(), subscriber); err != nil {
		respondError(c, err, "SMS list not found")
		return
	}

	c.JSON(http.StatusCreated, subscriber)
}

// ===========================
// SMS CAMPAIGN HANDLERS
// ===========================

// ListCampaigns handles GET /api/v1/sms/campaigns
func (h *SMSHandler) ListCampaigns(c *gin.Context) {
	orgID := organizationID(c)

	status := c.Query("status")
	limit := 50
	offset := 0

	campaigns, total, err := h.smsService.ListCampaigns(c.Request.Context(), orgID, status, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"campaigns":   campaigns,
		"can_approve": c.GetBool("can_approve"),
		"total":     total,
		"limit":     limit,
		"offset":    offset,
	})
}

// CreateCampaign handles POST /api/v1/sms/campaigns
func (h *SMSHandler) CreateCampaign(c *gin.Context) {
	campaign, ok := readSMSCampaign(c)
	if !ok {
		return
	}
	if err := h.smsService.CreateCampaign(c.Request.Context(), campaign); err != nil {
		respondCampaignError(c, err, "SMS list not found")
		return
	}

	c.JSON(http.StatusCreated, campaign)
}

// UpdateCampaign handles PUT /api/v1/sms/campaigns/:id
func (h *SMSHandler) UpdateCampaign(c *gin.Context) {
	campaign, ok := readSMSCampaign(c)
	if !ok {
		return
	}
	campaign.ID = c.Param("id")
	updated, err := h.smsService.UpdateCampaign(c.Request.Context(), campaign)
	if err != nil {
		respondCampaignError(c, err, "Campaign or SMS list not found")
		return
	}
	c.JSON(http.StatusOK, updated)
}

// readSMSCampaign reads what a person may set, or answers with the mistake.
func readSMSCampaign(c *gin.Context) (*domain.SMSCampaign, bool) {
	var req CreateSMSCampaignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return nil, false
	}
	campaign := &domain.SMSCampaign{
		OrganizationID:  organizationID(c),
		Name:            req.Name,
		ListID:          req.ListID,
		MessageTemplate: req.MessageTemplate,
		PlannedBudget:   req.PlannedBudget,
	}
	if req.ScheduledAt != nil && *req.ScheduledAt != "" {
		at, err := time.Parse(time.RFC3339, *req.ScheduledAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "scheduled_at must be a time such as 2027-01-31T09:00:00+07:00"})
			return nil, false
		}
		campaign.ScheduledAt = &at
	}
	return campaign, true
}

// SendCampaign handles POST /api/v1/sms/campaigns/:id/send
func (h *SMSHandler) SendCampaign(c *gin.Context) {
	id := c.Param("id")

	if err := h.smsService.SendCampaign(c.Request.Context(), organizationID(c), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Campaign not found"})
			return
		}
		if errors.Is(err, domain.ErrNotApproved) {
			respondCampaignError(c, err, "")
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Campaign sending initiated"})
}
