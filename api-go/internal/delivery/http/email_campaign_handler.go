package http

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/gin-gonic/gin"
)

// EmailCampaignHandler handles email campaign endpoints
type EmailCampaignHandler struct {
	emailCampaignService *service.EmailCampaignService
}

// NewEmailCampaignHandler creates a new email campaign handler
func NewEmailCampaignHandler(svc *service.EmailCampaignService) *EmailCampaignHandler {
	return &EmailCampaignHandler{emailCampaignService: svc}
}

// ===========================
// REQUEST STRUCTS
// ===========================

type CreateEmailABTestRequest struct {
	CampaignIDA       string `json:"campaign_id_a" binding:"required"`
	CampaignIDB       string `json:"campaign_id_b" binding:"required"`
	TestMetric        string `json:"test_metric"`
	SampleSizePercent int    `json:"sample_size_percent"`
}

type TrackEventRequest struct {
	SendID     string            `json:"send_id" binding:"required"`
	EventType  string            `json:"event_type" binding:"required"`
	Metadata   map[string]string `json:"metadata"`
}

// ===========================
// CAMPAIGN SEND
// ===========================

// SendCampaignEmail handles POST /api/v1/email/campaigns/:id/send
func (h *EmailCampaignHandler) SendCampaignEmail(c *gin.Context) {
	id := c.Param("id")

	if err := h.emailCampaignService.SendEmailCampaign(c.Request.Context(), organizationID(c), id); err != nil {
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

	c.JSON(http.StatusOK, gin.H{"message": "Campaign sending initiated", "campaign_id": id})
}

// ===========================
// CAMPAIGN ANALYTICS
// ===========================

// GetCampaignAnalytics handles GET /api/v1/email/campaigns/:id/analytics
func (h *EmailCampaignHandler) GetCampaignAnalytics(c *gin.Context) {
	id := c.Param("id")

	analytics, err := h.emailCampaignService.GetCampaignAnalytics(c.Request.Context(), organizationID(c), id)
	if err != nil {
		respondError(c, err, "Campaign not found")
		return
	}

	c.JSON(http.StatusOK, analytics)
}

// ===========================
// A/B TESTING
// ===========================

// CreateABTest handles POST /api/v1/email/ab-tests
func (h *EmailCampaignHandler) CreateABTest(c *gin.Context) {
	var req CreateEmailABTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	abTest, err := h.emailCampaignService.CreateABTest(c.Request.Context(), organizationID(c), service.CreateABTestRequest{
		CampaignIDA:       req.CampaignIDA,
		CampaignIDB:       req.CampaignIDB,
		TestMetric:        req.TestMetric,
		SampleSizePercent: req.SampleSizePercent,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Campaign not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, abTest)
}

// ListABTests handles GET /api/v1/email/ab-tests
func (h *EmailCampaignHandler) ListABTests(c *gin.Context) {
	orgID := organizationID(c)

	tests, err := h.emailCampaignService.ListABTests(c.Request.Context(), orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ab_tests": tests, "total": len(tests)})
}

// CompleteABTest handles POST /api/v1/email/ab-tests/:id/complete
func (h *EmailCampaignHandler) CompleteABTest(c *gin.Context) {
	id := c.Param("id")

	abTest, err := h.emailCampaignService.CompleteABTest(c.Request.Context(), organizationID(c), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "A/B test not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "A/B test completed",
		"winner":  abTest.Winner,
		"test":    abTest,
	})
}

// ===========================
// EMAIL TRACKING (Pixel Webhook)
// ===========================

// TrackEvent handles POST /api/v1/email/track
func (h *EmailCampaignHandler) TrackEvent(c *gin.Context) {
	var req TrackEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.emailCampaignService.TrackOrganizationEmailEvent(c.Request.Context(), organizationID(c), req.SendID, req.EventType, req.Metadata); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Send record not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Event tracked"})
}

// TrackOpen handles GET /api/v1/email/track/open (for tracking pixel)
func (h *EmailCampaignHandler) TrackOpen(c *gin.Context) {
	sendID := c.Query("send_id")
	if sendID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "send_id is required"})
		return
	}

	metadata := map[string]string{
		"ip_address":  c.ClientIP(),
		"user_agent":  c.GetHeader("User-Agent"),
	}

	if err := h.emailCampaignService.TrackEmailEvent(c.Request.Context(), sendID, "opened", metadata); err != nil {
		// Don't fail the request even if tracking fails (broken pixel)
	}

	// Return 1x1 transparent GIF
	gifData := []byte{
		0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00,
		0x80, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00, 0x21,
		0xF9, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2C, 0x00, 0x00,
		0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02, 0x44,
		0x01, 0x00, 0x3B,
	}
	c.Data(http.StatusOK, "image/gif", gifData)
}

// TrackClick handles GET /api/v1/email/track/click (for link tracking)
func (h *EmailCampaignHandler) TrackClick(c *gin.Context) {
	sendID := c.Query("send_id")
	redirectURL := c.Query("url")

	if sendID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "send_id is required"})
		return
	}

	ok, err := h.emailCampaignService.LinkInCampaign(c.Request.Context(), sendID, redirectURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "The link could not be checked"})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "Link not found"})
		return
	}

	// A click that cannot be counted still reaches its page.
	_ = h.emailCampaignService.TrackEmailEvent(c.Request.Context(), sendID, "clicked", map[string]string{"url": redirectURL})
	c.Redirect(http.StatusFound, redirectURL)
}

// ===========================
// UNSUBSCRIBE (public, the signed link is the only proof)
// ===========================

// UnsubscribePage handles GET /api/v1/email/unsubscribe. Mail scanners open every
// link, so it only shows the way to the button and changes nothing. The page asks
// for JSON to know what to show.
func (h *EmailCampaignHandler) UnsubscribePage(c *gin.Context) {
	noStore(c)
	already, err := h.emailCampaignService.CheckUnsubscribe(c.Request.Context(), c.Query("token"))
	if err != nil {
		unsubscribeError(c, err)
		return
	}
	if strings.Contains(c.GetHeader("Accept"), "application/json") {
		c.JSON(http.StatusOK, gin.H{"unsubscribed": already})
		return
	}
	c.Redirect(http.StatusSeeOther, service.UnsubscribePage(c.Query("token")))
}

// Unsubscribe handles POST /api/v1/email/unsubscribe, from the button on the page
// and from the one-click button of a mail program (RFC 8058).
func (h *EmailCampaignHandler) Unsubscribe(c *gin.Context) {
	noStore(c)
	if err := h.emailCampaignService.Unsubscribe(c.Request.Context(), c.Query("token")); err != nil {
		unsubscribeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unsubscribed": true})
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
}

func unsubscribeError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrInvalidUnsubscribeLink) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "This unsubscribe link is not valid"})
		return
	}
	log.Printf("unsubscribe: %v", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "Unsubscribing did not work, please try again"})
}
