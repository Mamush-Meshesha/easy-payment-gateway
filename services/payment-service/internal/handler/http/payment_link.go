package http

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/service"
)

// APIKeyValidator resolves a merchant API key (merchant-service).
type APIKeyValidator interface {
	ValidateApiKey(ctx context.Context, apiKey string) (isValid bool, merchantID uuid.UUID, env string, err error)
}

type PaymentLinkHandler struct {
	repo domain.PaymentLinkRepository
	keys APIKeyValidator
}

func NewPaymentLinkHandler(repo domain.PaymentLinkRepository, keys APIKeyValidator) *PaymentLinkHandler {
	return &PaymentLinkHandler{repo: repo, keys: keys}
}

// merchant authenticates the caller by X-API-Key, like /payments. The merchant
// is never taken from a client-supplied header.
func (h *PaymentLinkHandler) merchant(c *gin.Context) (uuid.UUID, bool) {
	apiKey := c.GetHeader("X-API-Key")
	if apiKey == "" || h.keys == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "X-API-Key header is required"})
		return uuid.Nil, false
	}
	ok, merchantID, _, err := h.keys.ValidateApiKey(c.Request.Context(), apiKey)
	if err != nil || !ok || merchantID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid API key"})
		return uuid.Nil, false
	}
	return merchantID, true
}

// ownedLink loads a link by the :id param and checks it belongs to merchantID.
// Another merchant's link answers 404, so IDs cannot be probed.
func (h *PaymentLinkHandler) ownedLink(c *gin.Context, merchantID uuid.UUID) (*domain.PaymentLink, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment link ID"})
		return nil, false
	}
	link, err := h.repo.GetLinkByID(id)
	if err != nil || link.MerchantID != merchantID {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment link not found"})
		return nil, false
	}
	return link, true
}

func generateSlug() string {
	bytes := make([]byte, 4)
	rand.Read(bytes)
	return fmt.Sprintf("plink_%s", hex.EncodeToString(bytes))
}

// CreatePaymentLink creates a new shareable payment link and generates its EMVCo QR payload
func (h *PaymentLinkHandler) CreatePaymentLink(c *gin.Context) {
	merchantID, ok := h.merchant(c)
	if !ok {
		return
	}

	var req domain.CreatePaymentLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	slug := generateSlug()
	var expiresAt *time.Time
	if req.ExpiresInHours > 0 {
		exp := time.Now().Add(time.Duration(req.ExpiresInHours) * time.Hour)
		expiresAt = &exp
	}

	// Generate EMVCo Dynamic QR Code Payload
	emvcoQR := service.GenerateDynamicEMVCoPayload(
		req.Title,
		"Addis Ababa",
		merchantID.String(),
		req.Amount,
		req.Currency,
	)

	linkType := req.LinkType
	if linkType == "" {
		linkType = domain.LinkTypeMultiUse
	}

	link := &domain.PaymentLink{
		ID:          uuid.Must(uuid.NewV7()),
		MerchantID:  merchantID,
		Slug:        slug,
		Title:       req.Title,
		Description: req.Description,
		Amount:      req.Amount,
		Currency:    req.Currency,
		LinkType:    linkType,
		Status:      domain.LinkStatusActive,
		ExpiresAt:   expiresAt,
		RedirectURL: req.RedirectURL,
		QRCodeData:  emvcoQR,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := h.repo.CreateLink(link); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create payment link"})
		return
	}

	c.JSON(http.StatusCreated, link)
}

// ListPaymentLinks lists links for the authenticated merchant
func (h *PaymentLinkHandler) ListPaymentLinks(c *gin.Context) {
	merchantID, ok := h.merchant(c)
	if !ok {
		return
	}

	links, err := h.repo.ListLinks(merchantID, 50, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list payment links"})
		return
	}

	c.JSON(http.StatusOK, links)
}

// GetPaymentLinkByID returns payment link details by UUID
func (h *PaymentLinkHandler) GetPaymentLinkByID(c *gin.Context) {
	merchantID, ok := h.merchant(c)
	if !ok {
		return
	}
	link, ok := h.ownedLink(c, merchantID)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, link)
}

// DeactivatePaymentLink deactivates an active link
func (h *PaymentLinkHandler) DeactivatePaymentLink(c *gin.Context) {
	merchantID, ok := h.merchant(c)
	if !ok {
		return
	}
	link, ok := h.ownedLink(c, merchantID)
	if !ok {
		return
	}
	if err := h.repo.UpdateLinkStatus(link.ID, domain.LinkStatusInactive); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to deactivate payment link"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deactivated", "id": link.ID})
}

// GetPublicPaymentLink is called by checkout pages when visitors view /pay/:slug
func (h *PaymentLinkHandler) GetPublicPaymentLink(c *gin.Context) {
	slug := c.Param("slug")
	link, err := h.repo.GetLinkBySlug(slug)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment link not found"})
		return
	}

	if link.Status != domain.LinkStatusActive {
		c.JSON(http.StatusGone, gin.H{"error": "this payment link is no longer active", "status": link.Status})
		return
	}

	if link.ExpiresAt != nil && time.Now().After(*link.ExpiresAt) {
		h.repo.UpdateLinkStatus(link.ID, domain.LinkStatusInactive)
		c.JSON(http.StatusGone, gin.H{"error": "this payment link has expired"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":          link.ID,
		"slug":        link.Slug,
		"merchantId":  link.MerchantID,
		"title":       link.Title,
		"description": link.Description,
		"amount":      link.Amount,
		"currency":    link.Currency,
		"status":      link.Status,
		"qrCodeData":  link.QRCodeData,
		"redirectUrl": link.RedirectURL,
	})
}
