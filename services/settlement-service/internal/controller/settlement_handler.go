package handler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// SettlementHandler exposes HTTP endpoints for triggering settlements and querying statements.
type SettlementHandler struct {
	svc service.SettlementService
}

func NewSettlementHandler(svc service.SettlementService) *SettlementHandler {
	return &SettlementHandler{svc: svc}
}

// InternalCallers are the services allowed to call the internal settlement API
// (manual domestic withdrawals and statements are triggered from the admin console).
var InternalCallers = []string{"admin-service"}

// RegisterInternalRoutes mounts the settlement API on the internal mTLS
// listener. Every route needs a verified client certificate whose SPIFFE
// identity is in InternalCallers. There is no public settlement route.
func (h *SettlementHandler) RegisterInternalRoutes(r *gin.Engine) {
	internal := r.Group("/internal/settlements", RequireServiceIdentity(InternalCallers...))
	{
		internal.POST("/trigger", h.HandleTriggerSettlement)
		internal.POST("/calculate", h.HandleCalculateSettlement)
		internal.GET("/:id", h.HandleGetSettlement)
		internal.GET("/statement", h.HandleGenerateStatement)
		internal.GET("", h.HandleListSettlements)
	}
}

type TriggerSettlementRequest struct {
	MerchantID     string `json:"merchantId" binding:"required"`
	Currency       string `json:"currency" binding:"required,len=3"`
	Amount         int64  `json:"amount" binding:"required,gt=0"`
	IdempotencyKey string `json:"idempotencyKey" binding:"required"`
}

// HandleTriggerSettlement creates and processes a payout instruction
// POST /internal/settlements/trigger
func (h *SettlementHandler) HandleTriggerSettlement(c *gin.Context) {
	var req TriggerSettlementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}

	merchantID, err := uuid.Parse(req.MerchantID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid merchantId format"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	payout, err := h.svc.CreateSettlement(ctx, merchantID, req.Currency, req.Amount, req.IdempotencyKey)
	if err != nil {
		log.Printf("[SettlementHandler] CreateSettlement failed: %v", err)
		if errors.Is(err, domain.ErrOwedToPayments) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create settlement: %v", err)})
		return
	}

	// Immediately attempt to process the payout
	if err := h.svc.ProcessSettlement(ctx, payout.ID); err != nil {
		log.Printf("[SettlementHandler] ProcessSettlement failed for payout %s: %v", payout.ID, err)
		c.JSON(http.StatusAccepted, gin.H{
			"payout":  payout,
			"warning": fmt.Sprintf("settlement created but processing encountered an error: %v", err),
		})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{"payout": payout})
}

// HandleGetSettlement retrieves a payout by ID.
// GET /internal/settlements/:id
func (h *SettlementHandler) HandleGetSettlement(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payout ID"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	payout, err := h.svc.GetPayout(ctx, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to fetch settlement: %v", err)})
		return
	}
	if payout == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "settlement payout not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"payout": payout})
}

// HandleListSettlements lists payouts for a merchant with pagination.
// GET /internal/settlements?merchantId=...&limit=20&offset=0
func (h *SettlementHandler) HandleListSettlements(c *gin.Context) {
	merchantIDStr := c.Query("merchantId")
	if merchantIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "merchantId query parameter is required"})
		return
	}
	merchantID, err := uuid.Parse(merchantIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid merchantId format"})
		return
	}

	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsedLimit, err := strconv.Atoi(l); err == nil && parsedLimit > 0 {
			limit = parsedLimit
		}
	}

	offset := 0
	if o := c.Query("offset"); o != "" {
		if parsedOffset, err := strconv.Atoi(o); err == nil && parsedOffset >= 0 {
			offset = parsedOffset
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	payouts, totalCount, err := h.svc.ListPayouts(ctx, merchantID, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to list settlements: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"payouts":    payouts,
		"totalCount": totalCount,
		"limit":      limit,
		"offset":     offset,
	})
}

type CalculateSettlementRequest struct {
	MerchantID  string `json:"merchantId" form:"merchantId" binding:"required"`
	Currency    string `json:"currency" form:"currency" binding:"required,len=3"`
	PeriodStart string `json:"periodStart" form:"periodStart" binding:"required"` // RFC 3339, inclusive
	PeriodEnd   string `json:"periodEnd" form:"periodEnd" binding:"required"`     // RFC 3339, exclusive
}

// parsePeriod reads a period request; a bad value is a 400, never a default.
func parsePeriod(req CalculateSettlementRequest) (uuid.UUID, time.Time, time.Time, error) {
	merchantID, err := uuid.Parse(req.MerchantID)
	if err != nil {
		return uuid.Nil, time.Time{}, time.Time{}, fmt.Errorf("invalid merchantId")
	}
	start, err1 := time.Parse(time.RFC3339, req.PeriodStart)
	end, err2 := time.Parse(time.RFC3339, req.PeriodEnd)
	if err1 != nil || err2 != nil || !start.Before(end) {
		return uuid.Nil, time.Time{}, time.Time{}, fmt.Errorf("periodStart and periodEnd must be RFC 3339 times with start before end")
	}
	return merchantID, start, end, nil
}

// settlementErrorStatus: missing configuration is 422, anything else 500.
func settlementErrorStatus(err error) int {
	switch {
	case errors.Is(err, domain.ErrNoTaxRate), errors.Is(err, domain.ErrNoMerchantCountry):
		return http.StatusUnprocessableEntity
	case errors.Is(err, service.ErrInvalidPeriod):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// HandleCalculateSettlement returns the merchant's ledger figures for a period.
// POST /internal/settlements/calculate
func (h *SettlementHandler) HandleCalculateSettlement(c *gin.Context) {
	var req CalculateSettlementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	merchantID, start, end, err := parsePeriod(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	calc, err := h.svc.CalculateSettlement(ctx, merchantID, req.Currency, start, end)
	if err != nil {
		c.JSON(settlementErrorStatus(err), gin.H{"error": fmt.Sprintf("failed to calculate settlement: %v", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"calculation": calc})
}

// HandleGenerateStatement returns the statement for a period.
// GET /internal/settlements/statement?merchantId=&currency=&periodStart=&periodEnd=
func (h *SettlementHandler) HandleGenerateStatement(c *gin.Context) {
	var req CalculateSettlementRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}
	merchantID, start, end, err := parsePeriod(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	stmt, err := h.svc.GenerateStatement(ctx, merchantID, req.Currency, start, end)
	if err != nil {
		c.JSON(settlementErrorStatus(err), gin.H{"error": fmt.Sprintf("failed to generate statement: %v", err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"statement": stmt})
}
