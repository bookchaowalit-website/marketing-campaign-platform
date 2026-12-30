package http

import (
	"errors"
	"net/http"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/gin-gonic/gin"
)

const organizationKey = "organization_id"

// organizationID returns the caller's organization. AuthMiddleware resolves it
// from the membership table; nothing the client sends can change it. On a route
// without the middleware it is empty, which matches no row.
func organizationID(c *gin.Context) string {
	return c.GetString(organizationKey)
}

// respondError answers 404 for a row outside the caller's organization and 500
// for anything else.
func respondError(c *gin.Context, err error, notFound string) {
	if errors.Is(err, domain.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": notFound})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}
