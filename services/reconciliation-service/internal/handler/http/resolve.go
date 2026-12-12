package http

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"payment-gateway/reconciliation-service/internal/domain"

	"github.com/gin-gonic/gin"
)

const (
	minReason = 5
	maxReason = 1000
	// ActorHeader carries the admin user id. admin-service sets it from the
	// verified session; the public gateway does not route here.
	ActorHeader = "X-Actor-Id"
)

type ResolveRequest struct {
	Reason    string `json:"reason"`
	Reference string `json:"reference"`
}

func (h *ReconciliationHandler) HandleResolveException(c *gin.Context) {
	actor := strings.TrimSpace(c.GetHeader(ActorHeader))
	if actor == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "the resolving admin is not identified"})
		return
	}
	var req ResolveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if n := utf8.RuneCountInString(reason); n < minReason || n > maxReason {
		c.JSON(http.StatusBadRequest, gin.H{"error": "give a reason of 5 to 1000 characters"})
		return
	}

	err := h.service.ResolveException(c.Request.Context(), c.Param("id"), actor, reason, strings.TrimSpace(req.Reference))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"message": "exception resolved"})
	case errors.Is(err, domain.ErrExceptionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrAlreadyResolved):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve the exception"})
	}
}
