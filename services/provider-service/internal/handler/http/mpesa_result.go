package http

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
)

// MPesaResultHandler receives Daraja's asynchronous results for B2C payouts and
// reversals. Each request's URL carries op, ref and an HMAC token (Daraja does
// not sign its results); a result without a valid token is ignored.
type MPesaResultHandler struct {
	store  domain.AsyncResultStore
	secret string
	now    func() time.Time
}

func NewMPesaResultHandler(store domain.AsyncResultStore, secret string) *MPesaResultHandler {
	return &MPesaResultHandler{store: store, secret: secret, now: time.Now}
}

// accepted is Daraja's expected acknowledgement.
func accepted(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "Accepted"})
}

func (h *MPesaResultHandler) authenticate(c *gin.Context) (op, ref string, ok bool) {
	op, ref = c.Query("op"), c.Query("ref")
	if op != domain.OpPayout && op != domain.OpRefund {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unknown operation"})
		return "", "", false
	}
	if err := integration.VerifyMPesaResultToken(h.secret, op, ref, c.Query("token")); err != nil {
		log.Printf("[MPESA_RESULT] rejected %s %s: %v", op, ref, err)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return "", "", false
	}
	return op, ref, true
}

// HandleResult stores the final result. ResultCode 0 is success; any other
// code is a final failure reported by Safaricom.
func (h *MPesaResultHandler) HandleResult(c *gin.Context) {
	op, ref, ok := h.authenticate(c)
	if !ok {
		return
	}
	raw, err := c.GetRawData()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unreadable body"})
		return
	}
	r, err := integration.ParseMPesaResult(op, ref, raw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid result body"})
		return
	}
	if r == nil {
		log.Printf("[MPESA_RESULT] %s %s: success without TransactionID ignored", op, ref)
		accepted(c)
		return
	}
	r.ReceivedAt = h.now()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	if err := h.store.Save(ctx, r); err != nil {
		log.Printf("[MPESA_RESULT] store %s %s: %v", op, ref, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "not stored"}) // Daraja retries
		return
	}
	log.Printf("[MPESA_RESULT] %s %s: %s (%s)", op, ref, r.Status, r.ResultCode)
	accepted(c)
}

// HandleTimeout: the request expired in Daraja's queue. Its outcome is not
// known, so nothing is stored; the operation stays pending for review.
func (h *MPesaResultHandler) HandleTimeout(c *gin.Context) {
	op, ref, ok := h.authenticate(c)
	if !ok {
		return
	}
	log.Printf("[MPESA_RESULT] %s %s: queue timeout, outcome unknown — needs review", op, ref)
	accepted(c)
}
