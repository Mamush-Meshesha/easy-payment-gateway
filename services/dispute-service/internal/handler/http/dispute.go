package http

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"payment-gateway/dispute-service/internal/domain"
	"payment-gateway/dispute-service/internal/service"
)

type DisputeHandler struct {
	orchestrator *service.DisputeOrchestrator
	repo         domain.DisputeRepository
}

func NewDisputeHandler(orchestrator *service.DisputeOrchestrator, repo domain.DisputeRepository) *DisputeHandler {
	return &DisputeHandler{
		orchestrator: orchestrator,
		repo:         repo,
	}
}

const (
	defaultPageSize = 25
	maxPageSize     = 100
)

// scope reads the tenant that dashboard-service has already verified. This API
// is internal (not routed by the gateway); every call is for one merchant in
// one environment, and a missing or bad scope is refused.
func scope(c *gin.Context) (uuid.UUID, string, bool) {
	merchantID, err := uuid.Parse(c.GetHeader("X-Merchant-Id"))
	env := c.GetHeader("X-Environment")
	if err != nil || merchantID == uuid.Nil || !domain.ValidEnvironment(env) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "X-Merchant-Id and X-Environment (TEST or LIVE) are required"})
		return uuid.Nil, "", false
	}
	return merchantID, env, true
}

// owned loads the dispute named in the path if it belongs to the caller's
// merchant and environment; otherwise it replies 404, so other merchants'
// disputes cannot even be confirmed to exist.
func (h *DisputeHandler) owned(c *gin.Context) (*domain.Dispute, bool) {
	merchantID, env, ok := scope(c)
	if !ok {
		return nil, false
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid dispute id"})
		return nil, false
	}
	d, err := h.repo.GetDispute(id)
	if err != nil && !errors.Is(err, domain.ErrDisputeNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load dispute"})
		return nil, false
	}
	if d == nil || d.MerchantID != merchantID || d.Environment != env {
		c.JSON(http.StatusNotFound, gin.H{"error": "dispute not found"})
		return nil, false
	}
	return d, true
}

func (h *DisputeHandler) ListDisputes(c *gin.Context) {
	merchantID, env, ok := scope(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	offset, _ := strconv.Atoi(c.Query("offset"))
	if offset < 0 {
		offset = 0
	}

	disputes, total, err := h.repo.ListDisputes(merchantID, env, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list disputes"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": disputes, "total": total})
}

func (h *DisputeHandler) GetDispute(c *gin.Context) {
	dispute, ok := h.owned(c)
	if !ok {
		return
	}

	// Fetch evidence as well
	evidence, _ := h.repo.ListEvidence(dispute.ID)

	now := time.Now()
	hoursRemaining := 0.0
	if dispute.DueBy.After(now) {
		hoursRemaining = dispute.DueBy.Sub(now).Hours()
	}
	isOverdue := now.After(dispute.DueBy)

	c.JSON(http.StatusOK, gin.H{
		"dispute":        dispute,
		"evidence":       evidence,
		"hoursRemaining": hoursRemaining,
		"isOverdue":      isOverdue,
	})
}

type PresignedEvidenceURLRequest struct {
	FileName string `json:"fileName" binding:"required"`
	MimeType string `json:"mimeType" binding:"required"`
}

func (h *DisputeHandler) GetPresignedEvidenceURL(c *gin.Context) {
	dispute, ok := h.owned(c)
	if !ok {
		return
	}
	disputeID := dispute.ID

	var req PresignedEvidenceURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	uploadURL, s3Key, expiresIn := h.orchestrator.GenerateEvidenceUploadURL(disputeID, req.FileName, req.MimeType)

	c.JSON(http.StatusOK, gin.H{
		"uploadUrl": uploadURL,
		"s3Key":     s3Key,
		"expiresIn": expiresIn,
	})
}

type AddEvidenceRequest struct {
	FileName string `json:"fileName" binding:"required"`
	S3Key    string `json:"s3Key" binding:"required"`
	MimeType string `json:"mimeType" binding:"required"`
}

func (h *DisputeHandler) AddEvidence(c *gin.Context) {
	dispute, ok := h.owned(c)
	if !ok {
		return
	}
	disputeID := dispute.ID

	var req AddEvidenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ev, err := h.orchestrator.SubmitEvidence(disputeID, req.FileName, req.S3Key, req.MimeType)
	if errors.Is(err, domain.ErrInvalidState) {
		c.JSON(http.StatusConflict, gin.H{"error": "this dispute is already decided"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, ev)
}

func (h *DisputeHandler) AcceptDispute(c *gin.Context) {
	dispute, ok := h.owned(c)
	if !ok {
		return
	}

	if err := h.orchestrator.AcceptDispute(dispute.ID); err != nil {
		if errors.Is(err, domain.ErrInvalidState) {
			c.JSON(http.StatusConflict, gin.H{"error": "this dispute can no longer be accepted"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to accept dispute"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ACCEPTED"})
}

// System endpoints (internal/webhooks)

type TriggerDisputeRequest struct {
	MerchantID  uuid.UUID `json:"merchantId" binding:"required"`
	PaymentID   uuid.UUID `json:"paymentId" binding:"required"`
	Environment string    `json:"environment" binding:"required"`
	Amount      int64     `json:"amount" binding:"required,gt=0"`
	Currency    string    `json:"currency" binding:"required,len=3"`
	Reason      string    `json:"reason" binding:"required"`
}

func (h *DisputeHandler) SystemTriggerDispute(c *gin.Context) {
	var req TriggerDisputeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	dispute, err := h.orchestrator.HandleIncomingDispute(req.MerchantID, req.PaymentID, req.Environment, req.Amount, req.Currency, domain.DisputeReason(req.Reason))
	if errors.Is(err, domain.ErrNotLive) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, domain.ErrNotDisputable) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, dispute)
}

func (h *DisputeHandler) SystemResolveDispute(c *gin.Context) {
	disputeIDStr := c.Param("id")
	disputeID, err := uuid.Parse(disputeIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid dispute id"})
		return
	}

	var req struct {
		Won bool `json:"won"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.orchestrator.ResolveDispute(disputeID, req.Won); err != nil {
		if errors.Is(err, domain.ErrInvalidState) {
			c.JSON(http.StatusConflict, gin.H{"error": "no such open dispute"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "dispute resolved"})
}
