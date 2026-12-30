package http

import (
	"net/http"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/gin-gonic/gin"
)

// NotificationHandler serves the notifications of the signed-in person.
type NotificationHandler struct {
	service *service.NotificationService
}

// NewNotificationHandler creates the handler.
func NewNotificationHandler(notifications *service.NotificationService) *NotificationHandler {
	return &NotificationHandler{service: notifications}
}

func (h *NotificationHandler) register(group *gin.RouterGroup) {
	group.GET("/notifications", h.list)
	group.GET("/notifications/unread-count", h.unreadCount)
	group.POST("/notifications/:id/read", h.markRead)
	group.POST("/notifications/read-all", h.markAllRead)
}

func (h *NotificationHandler) list(c *gin.Context) {
	list, err := h.service.List(c.Request.Context(), organizationID(c), c.GetString("user_id"))
	if err != nil {
		respondError(c, err, "Not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"notifications": list})
}

func (h *NotificationHandler) unreadCount(c *gin.Context) {
	count, err := h.service.UnreadCount(c.Request.Context(), organizationID(c), c.GetString("user_id"))
	if err != nil {
		respondError(c, err, "Not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"unread_count": count})
}

func (h *NotificationHandler) markRead(c *gin.Context) {
	if err := h.service.MarkRead(c.Request.Context(), organizationID(c), c.GetString("user_id"), c.Param("id")); err != nil {
		respondError(c, err, "Notification not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *NotificationHandler) markAllRead(c *gin.Context) {
	if err := h.service.MarkAllRead(c.Request.Context(), organizationID(c), c.GetString("user_id")); err != nil {
		respondError(c, err, "Not found")
		return
	}
	c.Status(http.StatusNoContent)
}
