package http

import (
	"errors"
	"io"
	"log"
	"net/http"

	"payment-gateway/payment-service/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// maxCallbackBody is far above any provider's notification.
const maxCallbackBody = 1 << 20

// HandleProviderCallback receives every provider's payment callback
// (/payments/callbacks/:provider). provider-service authenticates and reads it
// with the provider's own adapter; here a SUCCESS is applied only when the paid
// amount matches the stored payment (ResolveProviderCallback). Anything else is
// rejected with a non-2xx status, so the provider does not treat it as
// delivered, and the payment is left untouched.
func (h *PaymentHandler) HandleProviderCallback(c *gin.Context) {
	provider := c.Param("provider")
	if h.callbacks == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "callback verification not configured"})
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxCallbackBody))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unreadable body"})
		return
	}

	ctx := c.Request.Context()
	v, err := h.callbacks.VerifyCallback(ctx, provider, raw, c.Request.Header, c.Request.URL.RawQuery)
	if err == nil {
		err = h.applyCallback(c, provider, v)
	}
	if err != nil {
		code, msg := callbackError(err)
		log.Printf("[CALLBACK] %q refused (%d): %v", provider, code, err)
		if v.AckRejected != "" {
			c.Data(code, gin.MIMEJSON, []byte(v.AckRejected))
			return
		}
		c.JSON(code, gin.H{"error": msg})
		return
	}
	c.Data(http.StatusOK, gin.MIMEJSON, []byte(v.AckAccepted))
}

func (h *PaymentHandler) applyCallback(c *gin.Context, provider string, v domain.VerifiedCallback) error {
	paymentID, err := uuid.Parse(v.Reference)
	if err != nil {
		return domain.ErrCallbackMalformed
	}
	if err := h.orchestrator.ResolveProviderCallback(c.Request.Context(), domain.ProviderCallback{
		PaymentID:             paymentID,
		Status:                v.Status,
		Provider:              provider,
		ProviderID:            v.ProviderID,
		ProviderTransactionID: v.ExternalRef,
		PaidAmount:            v.PaidAmount,
		Currency:              v.Currency,
	}); err != nil {
		return err
	}
	log.Printf("[CALLBACK] %s: payment %s reported %s (%s)", provider, paymentID, v.Status, v.ExternalRef)
	return nil
}

func callbackError(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrCallbackSignature):
		return http.StatusUnauthorized, "invalid signature"
	case errors.Is(err, domain.ErrCallbackMalformed):
		return http.StatusBadRequest, "invalid payload"
	case errors.Is(err, domain.ErrCallbackProvider):
		return http.StatusNotFound, "unknown provider"
	case errors.Is(err, domain.ErrPaymentNotFound):
		return http.StatusNotFound, "payment not found"
	case errors.Is(err, domain.ErrCallbackMismatch), errors.Is(err, domain.ErrCallbackIncomplete):
		return http.StatusUnprocessableEntity, "callback does not match payment"
	case errors.Is(err, domain.ErrCallbackUnavailable):
		return http.StatusServiceUnavailable, "callback cannot be verified now"
	default:
		return http.StatusInternalServerError, "internal resolution error"
	}
}
