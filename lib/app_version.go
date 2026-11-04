package lib

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

const appVersionHeader = "x-suki-app-version"

var supportedAppVersion = regexp.MustCompile(`^2\.[0-9]+(?:\.[0-9]+)*(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func appVersionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// CORS preflights contain header names, not the application's header values.
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		values := c.Request.Header.Values(appVersionHeader)
		if len(values) != 1 || !supportedAppVersion.MatchString(strings.TrimSpace(values[0])) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "x-suki-app-version must be a 2.x version"})
			return
		}
		c.Next()
	}
}
