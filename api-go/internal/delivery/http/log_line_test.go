package http

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTheLogHoldsNoPersonalLink(t *testing.T) {
	line := logLine(gin.LogFormatterParams{Method: "GET", StatusCode: 303, Path: "/api/v1/email/unsubscribe?who=ann"})
	if strings.Contains(line, "ann") || !strings.Contains(line, "/api/v1/email/unsubscribe") {
		t.Error(line)
	}
}
