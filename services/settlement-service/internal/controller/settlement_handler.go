package handler

import (
	"context"
	"fmt"
	"log"
	"net/http"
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

func (h *SettlementHandler) RegisterRoutes(r *gin.Engine) {
	// Internal cluster routes
	internal := r.Group("/internal/settlements")
	{
		internal.POST("/trigger", h.HandleTriggerSettlement)
		internal.POST("/calculate", h.HandleCalculateSettlement)
		internal.GET("/:id", h.HandleGetSettlement)
		internal.GET("/:id/statement", h.HandleGenerateStatement)
		internal.GET("", h.HandleListSettlements)
	}

	// Public API Gateway routes (prefixed /api/v1/settlements)
	apiV1 := r.Group("/api/v1/settlements")
	{
		apiV1.POST("/trigger", h.HandleTriggerSettlement)
		apiV1.POST("/calculate", h.HandleCalculateSettlement)
		apiV1.GET("/:id", h.HandleGetSettlement)
		apiV1.GET("/:id/statement", h.HandleGenerateStatement)
		apiV1.GET("", h.HandleListSettlements)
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
	MerchantID  string   `json:"merchantId" binding:"required"`
	Currency    string   `json:"currency" binding:"required,len=3"`
	ReserveRate *float64 `json:"reserveRate"`
	PeriodStart *string  `json:"periodStart"`
	PeriodEnd   *string  `json:"periodEnd"`
}

// HandleCalculateSettlement executes the net settlement calculation formula
// POST /internal/settlements/calculate
func (h *SettlementHandler) HandleCalculateSettlement(c *gin.Context) {
	var req CalculateSettlementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}

	merchantID, err := uuid.Parse(req.MerchantID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid merchantId format"})
		return
	}

	reserveRate := 0.05
	if req.ReserveRate != nil && *req.ReserveRate >= 0.0 {
		reserveRate = *req.ReserveRate
	}

	periodEnd := time.Now().UTC()
	periodStart := periodEnd.AddDate(0, 0, -1) // T-1 default

	if req.PeriodStart != nil && *req.PeriodStart != "" {
		if t, err := time.Parse(time.RFC3339, *req.PeriodStart); err == nil {
			periodStart = t
		}
	}
	if req.PeriodEnd != nil && *req.PeriodEnd != "" {
		if t, err := time.Parse(time.RFC3339, *req.PeriodEnd); err == nil {
			periodEnd = t
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	calc, err := h.svc.CalculateSettlement(ctx, merchantID, req.Currency, periodStart, periodEnd, reserveRate)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to calculate settlement: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"calculation": calc})
}

// HandleGenerateStatement creates itemized statement metadata
// GET /internal/settlements/:id/statement
func (h *SettlementHandler) HandleGenerateStatement(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payout ID"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	stmt, err := h.svc.GenerateStatement(ctx, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to generate statement: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"statement": stmt})
}
