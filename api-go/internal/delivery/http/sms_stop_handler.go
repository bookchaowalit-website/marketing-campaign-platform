package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// The code in the link is the only proof, as with the mails. It stands after the
// "?", which the log leaves out.

// StopState handles GET /api/v1/sms/stop. It changes nothing: phones open links to preview them.
func (h *SMSHandler) StopState(c *gin.Context) {
	noStore(c)
	out, err := h.smsService.OptedOut(c.Request.Context(), c.Query("code"))
	if err != nil {
		unsubscribeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unsubscribed": out})
}

// Stop handles POST /api/v1/sms/stop, from the button on the page.
func (h *SMSHandler) Stop(c *gin.Context) {
	noStore(c)
	if err := h.smsService.OptOutByLink(c.Request.Context(), c.Query("code")); err != nil {
		unsubscribeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"unsubscribed": true})
}
