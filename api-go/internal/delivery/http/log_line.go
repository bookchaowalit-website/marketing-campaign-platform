package http

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// logLine writes a request without what follows the "?": it can hold a personal
// unsubscribe link or a sign-in code.
func logLine(p gin.LogFormatterParams) string {
	path, _, _ := strings.Cut(p.Path, "?")
	return fmt.Sprintf("%s %d %s %s %q %s\n", p.TimeStamp.Format(time.RFC3339), p.StatusCode, p.Latency, p.Method, path, p.ErrorMessage)
}
