package http

import (
	"errors"
	"net/http"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/gin-gonic/gin"
)

// CampaignApprovalHandler serves submit, approve and reject for every kind of
// campaign and post.
type CampaignApprovalHandler struct {
	service *service.CampaignApprovalService
}

// NewCampaignApprovalHandler creates the handler.
func NewCampaignApprovalHandler(approvals *service.CampaignApprovalService) *CampaignApprovalHandler {
	return &CampaignApprovalHandler{service: approvals}
}

// register adds the three steps to a group, for example /email/campaigns/:id/submit.
func (h *CampaignApprovalHandler) register(group *gin.RouterGroup, path, kind string) {
	group.POST(path+"/:id/submit", func(c *gin.Context) {
		h.answer(c, "awaiting_approval", h.service.Submit(c.Request.Context(), kind, organizationID(c), c.Param("id"), c.GetString("user_id")))
	})
	group.POST(path+"/:id/approve", func(c *gin.Context) {
		h.answer(c, "approved", h.service.Approve(c.Request.Context(), kind, organizationID(c), c.Param("id"), c.GetString("user_id")))
	})
	group.POST(path+"/:id/reject", func(c *gin.Context) {
		var req struct {
			Reason string `json:"reason"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "a rejection needs a reason"})
			return
		}
		h.answer(c, "rejected", h.service.Reject(c.Request.Context(), kind, organizationID(c), c.Param("id"), c.GetString("user_id"), req.Reason))
	})
}

func (h *CampaignApprovalHandler) answer(c *gin.Context, status string, err error) {
	if err != nil {
		respondCampaignError(c, err, "Not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "status": status})
}

// tellMayApprove adds can_approve to a list, so the page shows the buttons only
// to people who may use them. The server checks again on every step.
func (h *CampaignApprovalHandler) tellMayApprove(c *gin.Context) {
	may, err := h.service.MayApprove(c.Request.Context(), organizationID(c), c.GetString("user_id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "The role could not be read"})
		return
	}
	c.Set("can_approve", may)
}

// respondCampaignError gives the errors of campaigns their own status codes.
func respondCampaignError(c *gin.Context, err error, notFound string) {
	switch {
	case errors.Is(err, domain.ErrMayNotApprove):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrWrongState), errors.Is(err, domain.ErrNotApproved):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidCampaign):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		respondError(c, err, notFound)
	}
}
