package handler

import (
	"net/http"
	"slices"

	grpcauth "payment-gateway/go-grpc-auth"

	"github.com/gin-gonic/gin"
)

// RequireServiceIdentity lets a request through only when it arrived over
// mTLS with a verified certificate naming one of the allowed services.
// No certificate → 401; a valid certificate for another service → 403.
func RequireServiceIdentity(allowed ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := grpcauth.IdentityFromTLSState(c.Request.TLS)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "service identity required"})
			return
		}
		if !slices.Contains(allowed, id.ServiceName) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "service " + id.ServiceName + " is not allowed"})
			return
		}
		c.Next()
	}
}
