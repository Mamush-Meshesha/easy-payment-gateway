package http

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"payment-gateway/billing-service/internal/domain"
	"payment-gateway/billing-service/internal/service"
)

type BillingHandler struct {
	repo         domain.BillingRepository
	orchestrator *service.BillingOrchestrator
}

func NewBillingHandler(repo domain.BillingRepository, orchestrator *service.BillingOrchestrator) *BillingHandler {
	return &BillingHandler{
		repo:         repo,
		orchestrator: orchestrator,
	}
}

func (h *BillingHandler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1/billing")
	{
		// Plans
		api.POST("/plans", h.CreatePlan)
		api.GET("/plans", h.GetPlans)

		// Subscriptions
		api.POST("/subscriptions", h.CreateSubscription)
		api.GET("/subscriptions", h.GetSubscriptions)
		api.POST("/subscriptions/:id/cancel", h.CancelSubscription)
		api.POST("/subscriptions/prorate", h.ProrateSubscription)

		// Invoices & Dunning
		api.GET("/invoices", h.GetInvoices)
		api.GET("/invoices/:id", h.GetInvoice)
		api.POST("/invoices/:id/retry", h.RetryInvoice)
	}
}

func (h *BillingHandler) CreatePlan(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	if merchantIDStr == "undefined" {
		merchantIDStr = ""
	}

	var req struct {
		Name            string `json:"name" binding:"required"`
		Description     string `json:"description"`
		Amount          int64  `json:"amount" binding:"required,gt=0"`
		Currency        string `json:"currency" binding:"required,len=3"`
		Interval        string `json:"interval" binding:"required,oneof=DAY WEEK MONTH YEAR DAILY WEEKLY MONTHLY YEARLY"`
		IntervalCount   int    `json:"intervalCount"`
		TrialPeriodDays int    `json:"trialPeriodDays"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	merchantID, _ := uuid.Parse(merchantIDStr)

	count := req.IntervalCount
	if count <= 0 {
		count = 1
	}

	intervalClean := strings.ToUpper(req.Interval)
	if intervalClean == "DAILY" {
		intervalClean = "DAY"
	} else if intervalClean == "WEEKLY" {
		intervalClean = "WEEK"
	} else if intervalClean == "MONTHLY" {
		intervalClean = "MONTH"
	} else if intervalClean == "YEARLY" {
		intervalClean = "YEAR"
	}

	plan := &domain.Plan{
		ID:              uuid.Must(uuid.NewV7()),
		MerchantID:      merchantID,
		Name:            req.Name,
		Description:     req.Description,
		Amount:          req.Amount,
		Currency:        strings.ToUpper(req.Currency),
		Interval:        intervalClean,
		IntervalCount:   count,
		TrialPeriodDays: req.TrialPeriodDays,
		IsActive:        true,
	}

	if err := h.repo.CreatePlan(plan); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create plan"})
		return
	}

	c.JSON(http.StatusCreated, plan)
}

func (h *BillingHandler) CreateSubscription(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	if merchantIDStr == "undefined" {
		merchantIDStr = ""
	}

	var req struct {
		PlanID                 uuid.UUID `json:"plan_id" binding:"required"`
		CustomerID             string    `json:"customer_id" binding:"required"`
		DefaultPaymentMethodID uuid.UUID `json:"default_payment_method_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	merchantID, _ := uuid.Parse(merchantIDStr)

	// Validate Plan belongs to Merchant
	plan, err := h.repo.GetPlan(req.PlanID)
	if err != nil || (merchantID != uuid.Nil && plan.MerchantID != merchantID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}

	now := time.Now().UTC()
	status := domain.SubscriptionStatusActive
	periodStart := now
	var periodEnd time.Time
	var trialEndsAt *time.Time

	if plan.TrialPeriodDays > 0 {
		status = domain.SubscriptionStatusTrialing
		trialEnd := now.AddDate(0, 0, plan.TrialPeriodDays)
		trialEndsAt = &trialEnd
		periodEnd = trialEnd
	} else {
		_, periodEnd = service.CalculateNextPeriod(now, plan.Interval, plan.IntervalCount)
	}

	sub := &domain.Subscription{
		ID:                     uuid.Must(uuid.NewV7()),
		PlanID:                 req.PlanID,
		CustomerID:             req.CustomerID,
		MerchantID:             plan.MerchantID,
		DefaultPaymentMethodID: req.DefaultPaymentMethodID,
		Status:                 status,
		CurrentPeriodStart:     periodStart,
		CurrentPeriodEnd:       periodEnd,
		TrialEndsAt:            trialEndsAt,
		NextBillingAt:          &periodEnd,
	}

	if err := h.repo.CreateSubscription(sub); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create subscription"})
		return
	}

	c.JSON(http.StatusCreated, sub)
}

func (h *BillingHandler) GetSubscriptions(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	if merchantIDStr == "undefined" {
		merchantIDStr = ""
	}
	merchantID, _ := uuid.Parse(merchantIDStr)

	subs, err := h.repo.ListSubscriptions(merchantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch subscriptions"})
		return
	}

	c.JSON(http.StatusOK, subs)
}

func (h *BillingHandler) CancelSubscription(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription id"})
		return
	}

	err = h.repo.UpdateSubscriptionStatus(id, domain.SubscriptionStatusCanceled)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to cancel subscription"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "subscription canceled"})
}

func (h *BillingHandler) GetPlans(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	if merchantIDStr == "undefined" {
		merchantIDStr = ""
	}
	merchantID, _ := uuid.Parse(merchantIDStr)

	plans, err := h.repo.ListPlans(merchantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch plans"})
		return
	}

	c.JSON(http.StatusOK, plans)
}

// GetInvoices lists all invoices with pagination
// GET /api/v1/billing/invoices?limit=20&offset=0
func (h *BillingHandler) GetInvoices(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	if merchantIDStr == "undefined" {
		merchantIDStr = ""
	}
	merchantID, _ := uuid.Parse(merchantIDStr)

	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	offset := 0
	if o := c.Query("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	invoices, total, err := h.repo.ListInvoices(merchantID, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list invoices"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"invoices":   invoices,
		"totalCount": total,
		"limit":      limit,
		"offset":     offset,
	})
}

// GetInvoice retrieves single invoice details
// GET /api/v1/billing/invoices/:id
func (h *BillingHandler) GetInvoice(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invoice id"})
		return
	}

	inv, err := h.repo.GetInvoice(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "invoice not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"invoice": inv})
}

// ProrateSubscription calculates prorated amounts for mid-period plan upgrades or downgrades
// POST /api/v1/billing/subscriptions/prorate
func (h *BillingHandler) ProrateSubscription(c *gin.Context) {
	var req struct {
		PlanID            *uuid.UUID `json:"plan_id"`
		CurrentPlanAmount *float64   `json:"current_plan_amount"`
		NewPlanAmount     *float64   `json:"new_plan_amount"`
		DaysUsed          *int       `json:"days_used"`
		DaysRemaining     *int       `json:"days_remaining"`
		TotalDays         int        `json:"total_days"`
		Currency          string     `json:"currency"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	totalDays := req.TotalDays
	if totalDays <= 0 {
		totalDays = 30
	}

	currency := req.Currency
	if currency == "" {
		currency = "ETB"
	}

	var daysRemaining int
	var daysUsed int
	if req.DaysRemaining != nil {
		daysRemaining = *req.DaysRemaining
		daysUsed = totalDays - daysRemaining
		if daysUsed < 0 {
			daysUsed = 0
		}
	} else if req.DaysUsed != nil {
		daysUsed = *req.DaysUsed
		if daysUsed > totalDays {
			daysUsed = totalDays
		}
		daysRemaining = totalDays - daysUsed
	} else {
		// Default to half period if neither specified
		daysRemaining = totalDays / 2
		daysUsed = totalDays - daysRemaining
	}

	// 1. Direct plan amount comparison (e.g. from frontend interactive calculator)
	if req.CurrentPlanAmount != nil && req.NewPlanAmount != nil {
		curr := *req.CurrentPlanAmount
		next := *req.NewPlanAmount
		refundCredit := math.Round((curr * float64(daysRemaining)) / float64(totalDays))
		newCharge := math.Round((next * float64(daysRemaining)) / float64(totalDays))
		netCharge := newCharge - refundCredit

		c.JSON(http.StatusOK, gin.H{
			"refund_credit":     int64(refundCredit),
			"new_charge_amount": int64(newCharge),
			"net_charge":        int64(netCharge),
			"proration_amount":  int64(netCharge),
			"currency":          currency,
			"days_remaining":    daysRemaining,
			"total_days":        totalDays,
		})
		return
	}

	// 2. If PlanID is provided, look up the plan
	if req.PlanID != nil {
		plan, err := h.repo.GetPlan(*req.PlanID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
			return
		}

		quote := service.CalculateProration(plan.Amount, daysUsed, totalDays, plan.Currency)
		quote.PlanID = plan.ID

		c.JSON(http.StatusOK, gin.H{
			"proration":         quote,
			"refund_credit":     quote.ProratedAmount,
			"new_charge_amount": quote.ProratedAmount,
			"net_charge":        quote.ProratedAmount,
			"proration_amount":  quote.ProratedAmount,
			"currency":          plan.Currency,
			"days_remaining":    quote.DaysRemaining,
			"total_days":        quote.TotalDays,
		})
		return
	}

	c.JSON(http.StatusBadRequest, gin.H{"error": "either plan_id or (current_plan_amount and new_plan_amount) is required"})
}

// RetryInvoice triggers a manual or dunning payment retry for a past-due subscription invoice
// POST /api/v1/billing/invoices/:id/retry
func (h *BillingHandler) RetryInvoice(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invoice id"})
		return
	}

	if h.orchestrator == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "orchestrator unavailable"})
		return
	}

	inv, err := h.orchestrator.RetryInvoice(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusAccepted, gin.H{
			"invoice": inv,
			"warning": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Invoice payment retry succeeded",
		"invoice": inv,
	})
}
