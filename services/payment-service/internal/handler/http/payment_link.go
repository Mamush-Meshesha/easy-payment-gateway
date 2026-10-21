package http

import (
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

type PaymentLinkHandler struct {
	repo domain.PaymentLinkRepository
}

func NewPaymentLinkHandler(repo domain.PaymentLinkRepository) *PaymentLinkHandler {
	return &PaymentLinkHandler{repo: repo}
}

func generateSlug() string {
	bytes := make([]byte, 4)
	rand.Read(bytes)
	return fmt.Sprintf("plink_%s", hex.EncodeToString(bytes))
}

// CreatePaymentLink creates a new shareable payment link and generates its EMVCo QR payload
func (h *PaymentLinkHandler) CreatePaymentLink(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	merchantID, _ := uuid.Parse(merchantIDStr)
	if merchantID == uuid.Nil {
		merchantID = uuid.Must(uuid.NewV7())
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create payment link: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, link)
}

// ListPaymentLinks lists links for the authenticated merchant
func (h *PaymentLinkHandler) ListPaymentLinks(c *gin.Context) {
	merchantIDStr := c.GetHeader("X-Merchant-Id")
	merchantID, _ := uuid.Parse(merchantIDStr)

	links, err := h.repo.ListLinks(merchantID, 50, 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list payment links"})
		return
	}

	c.JSON(http.StatusOK, links)
}

// GetPaymentLinkByID returns payment link details by UUID
func (h *PaymentLinkHandler) GetPaymentLinkByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment link ID"})
		return
	}

	link, err := h.repo.GetLinkByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, link)
}

// DeactivatePaymentLink deactivates an active link
func (h *PaymentLinkHandler) DeactivatePaymentLink(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment link ID"})
		return
	}

	if err := h.repo.UpdateLinkStatus(id, domain.LinkStatusInactive); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to deactivate payment link"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deactivated", "id": id})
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
