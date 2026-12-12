package handler

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"payment-gateway/settlement-service/internal/domain"
)

// PublicPayoutsHandler lets a merchant list its own payouts with its API key
// (GET /api/v1/payouts). The key decides the merchant and the environment.
type PublicPayoutsHandler struct {
	repo     domain.PayoutRepository
	merchant domain.MerchantClient
}

func NewPublicPayoutsHandler(repo domain.PayoutRepository, merchant domain.MerchantClient) *PublicPayoutsHandler {
	return &PublicPayoutsHandler{repo: repo, merchant: merchant}
}

func (h *PublicPayoutsHandler) RegisterRoutes(r *gin.Engine) {
	r.GET("/api/v1/payouts", h.List)
}

type payoutDestination struct {
	Method   string `json:"method"`
	Country  string `json:"country"`
	Provider string `json:"provider"`
	Account  string `json:"account"` // masked
}

type publicPayout struct {
	ID                string            `json:"id"`
	Status            string            `json:"status"`
	Amount            int64             `json:"amount"`
	Currency          string            `json:"currency"`
	Destination       payoutDestination `json:"destination"`
	PaymentID         *uuid.UUID        `json:"paymentId,omitempty"` // the cross-border payment it pays out
	ProviderReference string            `json:"providerReference,omitempty"`
	CreatedAt         time.Time         `json:"createdAt"`
	UpdatedAt         time.Time         `json:"updatedAt"`
}

func mask(account string) string {
	if len(account) <= 4 {
		return account
	}
	return strings.Repeat("*", len(account)-4) + account[len(account)-4:]
}

func (h *PublicPayoutsHandler) List(c *gin.Context) {
	apiKey := c.GetHeader("X-API-Key")
	if apiKey == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_api_key", "message": "X-API-Key header is required"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	merchantID, env, ok, err := h.merchant.ValidateApiKey(ctx, apiKey)
	if err != nil {
		log.Printf("[PAYOUTS] api key check failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "service_unavailable", "message": "Could not verify the API key, try again"})
		return
	}
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_api_key", "message": "The provided API key is invalid or has been revoked"})
		return
	}

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	payouts, total, err := h.repo.ListMerchantPayouts(ctx, merchantID, env, limit, offset)
	if err != nil {
		log.Printf("[PAYOUTS] list %s: %v", merchantID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}
	data := make([]publicPayout, 0, len(payouts))
	for _, p := range payouts {
		data = append(data, publicPayout{
			ID: p.ID.String(), Status: string(p.Status), Amount: p.Amount, Currency: p.Currency,
			Destination: payoutDestination{Method: p.DestinationMethod, Country: p.DestinationCountry,
				Provider: p.ProviderCode, Account: mask(p.DestinationToken)},
			PaymentID: p.PaymentID, ProviderReference: p.ProviderReference, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data, "total": total, "limit": limit, "offset": offset})
}
