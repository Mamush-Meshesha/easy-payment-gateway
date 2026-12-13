package http

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	apierrors "payment-gateway/go-apierrors"
	"payment-gateway/payment-service/internal/domain"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
)

type PaymentHandler struct {
	orchestrator domain.PaymentOrchestrator
	callbacks    domain.CallbackVerifier
}

// NewPaymentHandler builds the HTTP handler. Pass a CallbackVerifier to accept
// provider callbacks; without one every callback is rejected (fail closed).
func NewPaymentHandler(orchestrator domain.PaymentOrchestrator, callbacks ...domain.CallbackVerifier) *PaymentHandler {
	h := &PaymentHandler{orchestrator: orchestrator}
	if len(callbacks) > 0 {
		h.callbacks = callbacks[0]
	}
	return h
}

type CreatePaymentRequest struct {
	MerchantReference string `json:"merchantReference" binding:"required"`
	Amount            int64  `json:"amount" binding:"required,gt=0"`
	Currency          string `json:"currency" binding:"required,currency"`
	CustomerID        string `json:"customerId"`
	IPAddress         string `json:"ipAddress"`
	// Domestic payments name the method; cross-border payments
	// (settlementCurrency set) are routed by the corridor instead.
	PaymentMethod string    `json:"paymentMethod" binding:"required_without=SettlementCurrency"`
	ProviderID    uuid.UUID `json:"providerId"` // without it, the provider of the method
	ReturnURL     string    `json:"returnUrl"`
	CancelURL     string    `json:"cancelUrl"`
	PayerPhone    string    `json:"payerPhone"`                             // required for push-to-phone methods (M-Pesa)
	PayerCountry  string    `json:"payerCountry" binding:"omitempty,len=2"` // ISO 3166-1 alpha-2
	// Who pays. Cross-border payments need it where the law asks for it.
	Payer domain.PayerDetails `json:"payer"`
	// Cross-border: the merchant is paid in this currency. fxLockId is a quote
	// from GET /api/v1/fx/quote; without one the current rate is locked.
	SettlementCurrency string `json:"settlementCurrency" binding:"omitempty,currency"`
	FxLockID           string `json:"fxLockId" binding:"omitempty,max=64"`
	// QuoteID is a quote from POST /api/v1/quotes: the payment must have exactly
	// its terms and gets its fee and rate.
	QuoteID uuid.UUID `json:"quoteId"`
}

// HandleCreatePayment accepts a payment creation request authenticated via X-API-Key.
//
// @Summary      Create a payment
// @Description  Initiates a new payment. Requires X-API-Key and Idempotency-Key headers.
// @Tags         Payments
// @Accept       json
// @Produce      json
// @Param        X-API-Key        header  string                true  "API Key (sk_live_... or sk_test_...)"
// @Param        Idempotency-Key  header  string                true  "Idempotency key for safe retries"
// @Param        body             body    CreatePaymentRequest  true  "Payment details"
// @Success      200  {object}  domain.PaymentResponse
// @Success      202  {object}  domain.PaymentResponse
// @Failure      400  {object}  apierrors.APIError
// @Failure      401  {object}  apierrors.APIError
// @Failure      409  {object}  apierrors.APIError
// @Failure      422  {object}  apierrors.APIError
// @Failure      500  {object}  apierrors.APIError
// @Router       /payments [post]
func (h *PaymentHandler) HandleCreatePayment(c *gin.Context) {
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		apierrors.BadRequest(c, apierrors.ErrCodeMissingIdempotencyKey, "Idempotency-Key header is required")
		return
	}

	apiKey := c.GetHeader("X-API-Key")
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key header is required")
		return
	}

	// Read and hash raw payload for idempotency
	rawData, err := c.GetRawData()
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPayload, "Failed to read request body")
		return
	}

	hash := sha256.Sum256(rawData)
	payloadHash := hex.EncodeToString(hash[:])

	var req CreatePaymentRequest
	if err := json.Unmarshal(rawData, &req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidJSON, "Request body must be valid JSON")
		return
	}

	// Ensure struct bindings (like gt=0) are validated since we manually unmarshaled
	if err := binding.Validator.ValidateStruct(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}

	paymentReq := &domain.PaymentRequest{
		IdempotencyKey:     idemKey,
		APIKey:             apiKey,
		MerchantReference:  req.MerchantReference,
		Amount:             req.Amount,
		Currency:           req.Currency,
		CustomerID:         req.CustomerID,
		IPAddress:          req.IPAddress,
		PaymentMethod:      req.PaymentMethod,
		ProviderID:         req.ProviderID,
		ReturnURL:          req.ReturnURL,
		CancelURL:          req.CancelURL,
		PayerPhone:         req.PayerPhone,
		PayerCountry:       req.PayerCountry,
		Payer:              req.Payer,
		SettlementCurrency: req.SettlementCurrency,
		FxLockID:           req.FxLockID,
		QuoteID:            req.QuoteID,
	}

	res, err := h.orchestrator.ProcessPayment(c.Request.Context(), paymentReq, payloadHash)
	if err != nil {
		if errors.Is(err, domain.ErrIdempotencyMismatch) {
			apierrors.Conflict(c, apierrors.ErrCodeIdempotencyMismatch, "The Idempotency-Key was already used with a different payload. Use a new key for a new request.")
			return
		}
		if err.Error() == "invalid api key" {
			apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
			return
		}
		if errors.Is(err, domain.ErrRiskBlocked) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodeRiskRejected, "Payment blocked by risk evaluation")
			return
		}
		if errors.Is(err, domain.ErrProviderFailed) {
			apierrors.BadGateway(c, apierrors.ErrCodeProviderUnavailable, "The payment provider rejected the request")
			return
		}
		if errors.Is(err, domain.ErrPayerCountryRequired) {
			apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
			return
		}
		if quoteRefused(c, err) {
			return
		}
		log.Printf("[ERROR] ProcessPayment internal error: %v", err)
		apierrors.InternalError(c, c.GetHeader("X-Trace-Id"))
		return
	}

	// Map internal state to HTTP status codes
	switch res.Status {
	case domain.StateSucceeded:
		c.JSON(http.StatusOK, res)
	case domain.StateFailed:
		c.JSON(http.StatusUnprocessableEntity, res)
	case domain.StateCreated, domain.StateInitiated, domain.StateProcessing, domain.StatePending, domain.StateUnknown, domain.StateCompletionPending, domain.StateRequiresAction, domain.StateInReview:
		c.JSON(http.StatusAccepted, res)
	default:
		c.JSON(http.StatusOK, res)
	}
}

type RefundPaymentRequest struct {
	Amount int64  `json:"amount" binding:"required,gt=0"`
	Reason string `json:"reason"`
	// Cross-border: refuse when the refund costs more than this in the settlement currency.
	MaxMerchantAmount int64 `json:"maxMerchantAmount" binding:"gte=0"`
}

// HandleRefundPayment refunds a previously successful payment.
//
// @Summary      Refund a payment
// @Description  Initiates a refund against a SUCCEEDED payment. Partial refunds are supported.
// @Tags         Payments
// @Accept       json
// @Produce      json
// @Param        X-API-Key        header  string               true  "API Key"
// @Param        Idempotency-Key  header  string               true  "Idempotency key"
// @Param        id               path    string               true  "Payment ID"
// @Param        body             body    RefundPaymentRequest true  "Refund details"
// @Success      200  {object}  domain.RefundResponse
// @Success      202  {object}  domain.RefundResponse
// @Failure      400  {object}  apierrors.APIError
// @Failure      401  {object}  apierrors.APIError
// @Failure      409  {object}  apierrors.APIError
// @Failure      422  {object}  apierrors.APIError
// @Failure      500  {object}  apierrors.APIError
// @Router       /payments/{id}/refund [post]
func (h *PaymentHandler) HandleRefundPayment(c *gin.Context) {
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		apierrors.BadRequest(c, apierrors.ErrCodeMissingIdempotencyKey, "Idempotency-Key header is required")
		return
	}

	paymentIDStr := c.Param("id")
	paymentID, err := uuid.Parse(paymentIDStr)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPaymentID, "Payment ID must be a valid UUID")
		return
	}

	apiKey := c.GetHeader("X-API-Key")
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key header is required")
		return
	}

	rawData, err := c.GetRawData()
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPayload, "Failed to read request body")
		return
	}

	hash := sha256.Sum256(rawData)
	payloadHash := hex.EncodeToString(hash[:])

	var req RefundPaymentRequest
	if err := json.Unmarshal(rawData, &req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidJSON, "Request body must be valid JSON")
		return
	}
	if err := binding.Validator.ValidateStruct(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}

	refundReq := &domain.RefundRequest{
		IdempotencyKey: idemKey,
		PaymentID:      paymentID,
		Amount:         req.Amount,
		Reason:         req.Reason,
		APIKey:         apiKey,

		MaxMerchantAmount: req.MaxMerchantAmount,
	}

	res, err := h.orchestrator.ProcessRefund(c.Request.Context(), refundReq, payloadHash)
	if err != nil {
		if errors.Is(err, domain.ErrIdempotencyMismatch) {
			apierrors.Conflict(c, apierrors.ErrCodeIdempotencyMismatch, "The Idempotency-Key was already used with a different payload. Use a new key for a new request.")
			return
		}
		if err.Error() == "invalid api key" {
			apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
			return
		}
		if errors.Is(err, domain.ErrPaymentNotFound) {
			apierrors.NotFound(c, apierrors.ErrCodePaymentNotFound, "No payment found with the provided ID")
			return
		}
		if errors.Is(err, domain.ErrOptimisticLockFailed) || errors.Is(err, domain.ErrRefundAmount) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodeRefundExceedsAmount, "Refund amount exceeds the remaining refundable amount for this payment")
			return
		}
		if errors.Is(err, domain.ErrInvalidState) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodePaymentNotRefundable, "Payment is not in a refundable state")
			return
		}
		if errors.Is(err, domain.ErrRefundNotCovered) || errors.Is(err, domain.ErrRefundCost) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodePaymentNotRefundable, err.Error())
			return
		}
		if errors.Is(err, domain.ErrFXQuote) || errors.Is(err, domain.ErrCrossBorderUnavailable) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodePaymentNotRefundable, "There is no exchange rate for this refund now; try again later")
			return
		}
		log.Printf("[ERROR] ProcessRefund internal error: %v", err)
		apierrors.InternalError(c, c.GetHeader("X-Trace-Id"))
		return
	}

	switch res.Status {
	case domain.RefundStateRefunded:
		c.JSON(http.StatusOK, res)
	case domain.RefundStateFailed:
		c.JSON(http.StatusUnprocessableEntity, res)
	default:
		c.JSON(http.StatusAccepted, res)
	}
}

// HandleGetPayment returns complete payment details for a given payment ID.
//
// @Summary      Get payment details
// @Description  Retrieves a payment of the API key's merchant and environment.
// @Tags         Payments
// @Produce      json
// @Param        X-API-Key  header  string  true  "API Key (sk_live_... or sk_test_...)"
// @Param        id  path  string  true  "Payment ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  apierrors.APIError
// @Failure      401  {object}  apierrors.APIError
// @Failure      404  {object}  apierrors.APIError
// @Router       /payments/{id} [get]
func (h *PaymentHandler) HandleGetPayment(c *gin.Context) {
	paymentIDStr := c.Param("id")
	paymentID, err := uuid.Parse(paymentIDStr)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPaymentID, "Payment ID must be a valid UUID")
		return
	}

	apiKey := getAPIKey(c)
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key header is required")
		return
	}

	payment, err := h.orchestrator.GetPaymentForAPIKey(c.Request.Context(), apiKey, paymentID)
	switch {
	case errors.Is(err, domain.ErrInvalidAPIKey):
		apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The API key is not valid")
		return
	case errors.Is(err, domain.ErrPaymentNotFound):
		apierrors.NotFound(c, apierrors.ErrCodePaymentNotFound, "No payment found with the provided ID")
		return
	case err != nil:
		log.Printf("[GetPayment] %s: %v", paymentID, err)
		apierrors.InternalError(c, c.GetHeader("X-Trace-Id"))
		return
	}

	var provIDStr *string
	if payment.ProviderID != nil {
		s := payment.ProviderID.String()
		provIDStr = &s
	}

	body := gin.H{
		"id":                 payment.ID.String(),
		"paymentId":          payment.ID.String(),
		"payment_id":         payment.ID.String(),
		"merchantId":         payment.MerchantID.String(),
		"merchant_id":        payment.MerchantID.String(),
		"environment":        payment.Environment,
		"merchantReference":  payment.MerchantReference,
		"merchant_reference": payment.MerchantReference,
		"amount":             payment.Amount,
		"refundedAmount":     payment.RefundedAmount,
		"refunded_amount":    payment.RefundedAmount,
		"currency":           payment.Currency,
		"status":             string(payment.Status),
		"providerId":         provIDStr,
		"provider_id":        provIDStr,
		"customerId":         payment.CustomerID,
		"customer_id":        payment.CustomerID,
		"ipAddress":          payment.IPAddress,
		"ip_address":         payment.IPAddress,
		"paymentMethod":      payment.PaymentMethod,
		"payment_method":     payment.PaymentMethod,
		"version":            payment.Version,
		"createdAt":          payment.CreatedAt,
		"created_at":         payment.CreatedAt,
		"updatedAt":          payment.UpdatedAt,
		"updated_at":         payment.UpdatedAt,
	}
	if payment.PayerCountry != "" {
		body["payerCountry"] = payment.PayerCountry
	}
	if payment.CheckoutSessionID != nil {
		body["checkoutSessionId"] = payment.CheckoutSessionID
	}
	if payment.IsCrossBorder {
		body["settlementCurrency"] = payment.SettlementCurrency
		body["settlementAmount"] = payment.SettlementAmount
		body["fxRate"] = payment.FxRate
		body["settlementStatus"] = payment.SettlementStatus
	}
	c.JSON(http.StatusOK, body)
}

// HandleGetPublicPayment returns public-safe payment details for the checkout page.
//
// @Summary      Get payment for checkout
// @Description  Returns public-safe payment details. Used by the hosted checkout page.
// @Tags         Checkout
// @Produce      json
// @Param        id  path  string  true  "Payment ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  apierrors.APIError
// @Failure      404  {object}  apierrors.APIError
// @Router       /checkout/payments/{id} [get]
func (h *PaymentHandler) HandleGetPublicPayment(c *gin.Context) {
	paymentIDStr := c.Param("id")
	paymentID, err := uuid.Parse(paymentIDStr)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPaymentID, "Payment ID must be a valid UUID")
		return
	}

	payment, err := h.orchestrator.GetPaymentByID(c.Request.Context(), paymentID)
	if err != nil {
		apierrors.NotFound(c, apierrors.ErrCodePaymentNotFound, "No payment found with the provided ID")
		return
	}

	// The payer must see who they are paying: no name, no checkout (fail closed).
	merchantName, err := h.orchestrator.GetMerchantName(c.Request.Context(), payment.MerchantID)
	if err != nil || merchantName == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "merchant_verification_unavailable",
			"message": "Unable to verify this merchant right now",
		})
		return
	}

	// Only the methods the merchant has switched on; an empty list means none.
	allowedMethods, err := h.orchestrator.GetAllowedPaymentMethods(c.Request.Context(), payment.MerchantID)
	if err != nil {
		log.Printf("[ERROR] GetAllowedPaymentMethods failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "merchant_verification_unavailable",
			"message": "Unable to load this merchant's payment methods right now",
		})
		return
	}

	// Normalize uppercase and deduplicate while preserving order
	seen := make(map[string]bool, len(allowedMethods))
	deduped := make([]string, 0, len(allowedMethods))
	for _, m := range allowedMethods {
		upper := strings.ToUpper(strings.TrimSpace(m))
		if upper == "" || seen[upper] {
			continue
		}
		seen[upper] = true
		deduped = append(deduped, upper)
	}
	allowedMethods = deduped
	// A cross-border payment collects through its corridor's provider only.
	if payment.CorridorID != "" {
		allowedMethods = corridorMethods(allowedMethods, payment.PaymentMethod)
	}

	// Return only public-safe fields for the checkout page
	body := gin.H{
		"id":                    payment.ID.String(),
		"amount":                payment.Amount,
		"currency":              payment.Currency,
		"status":                string(payment.Status),
		"environment":           payment.Environment,
		"merchantName":          merchantName,
		"paymentMethod":         payment.PaymentMethod,
		"allowedPaymentMethods": allowedMethods,
		"returnUrl":             payment.ReturnURL,
		"cancelUrl":             payment.CancelURL,
	}
	if payment.CheckoutURL != "" {
		body["checkoutUrl"] = payment.CheckoutURL
	}
	if payment.IsCrossBorder {
		// What the merchant receives, at the rate locked for this payment.
		body["settlementCurrency"] = payment.SettlementCurrency
		body["settlementAmount"] = payment.SettlementAmount
		body["fxRate"] = payment.FxRate
	}
	c.JSON(http.StatusOK, body)
}

// corridorMethods keeps only the corridor's collection method, if the merchant has it on.
func corridorMethods(allowed []string, corridorMethod string) []string {
	for _, m := range allowed {
		if domain.MethodEnabled([]string{corridorMethod}, m) {
			return []string{m}
		}
	}
	return []string{}
}

type ProcessPublicPaymentBody struct {
	PaymentMethod string `json:"paymentMethod"`
	PhoneNumber   string `json:"phoneNumber"`
	PayerCountry  string `json:"payerCountry" binding:"omitempty,len=2"` // ISO 3166-1 alpha-2
	// Who pays; needed when the answer is payer_details_required.
	Payer domain.PayerDetails `json:"payer"`
}

// HandleProcessPublicPayment is used by the frontend checkout page to finalize payment.
//
// @Summary      Process checkout payment
// @Description  Finalizes a payment from the hosted checkout page.
// @Tags         Checkout
// @Produce      json
// @Param        id    path    string                   true  "Payment ID"
// @Param        body  body    ProcessPublicPaymentBody false "Checkout parameters"
// @Success      200   {object} domain.PublicPaymentResponse
// @Failure      400   {object} apierrors.APIError
// @Failure      404   {object} apierrors.APIError
// @Failure      500   {object} apierrors.APIError
// @Router       /checkout/payments/{id}/process [post]
func (h *PaymentHandler) HandleProcessPublicPayment(c *gin.Context) {
	paymentIDStr := c.Param("id")
	paymentID, err := uuid.Parse(paymentIDStr)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPaymentID, "Payment ID must be a valid UUID")
		return
	}

	var body ProcessPublicPaymentBody
	_ = c.ShouldBindJSON(&body)

	req := &domain.PublicPaymentRequest{
		PaymentID:     paymentID,
		PaymentMethod: body.PaymentMethod,
		PhoneNumber:   body.PhoneNumber,
		PayerCountry:  body.PayerCountry,
		Payer:         body.Payer,
		IPAddress:     c.ClientIP(),
	}

	res, err := h.orchestrator.ProcessPublicPayment(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, domain.ErrPaymentNotFound) {
			apierrors.NotFound(c, apierrors.ErrCodePaymentNotFound, "No payment found with the provided ID")
			return
		}
		if errors.Is(err, domain.ErrPaymentNotPayable) {
			c.JSON(http.StatusConflict, gin.H{
				"error":   "payment_not_payable",
				"message": "This payment has already been started or has ended. Reload to see its status.",
			})
			return
		}
		if complianceRefused(c, err) {
			return
		}
		log.Printf("[ERROR] ProcessPublicPayment failed: %v", err)
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":   "payment_processing_failed",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, res)
}

type CreatePublicMerchantPaymentBody struct {
	Amount        int64  `json:"amount" binding:"required,gt=0"`
	Currency      string `json:"currency" binding:"required,currency"`
	PaymentMethod string `json:"paymentMethod"`
	CustomerNote  string `json:"customerNote"`
	CustomerID    string `json:"customerId"`
}

// HandleGetPublicMerchant returns verified public merchant details for a static per-tenant QR code.
func (h *PaymentHandler) HandleGetPublicMerchant(c *gin.Context) {
	merchantIDStr := c.Param("merchantId")
	merchantID, err := uuid.Parse(merchantIDStr)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, "Merchant ID must be a valid UUID")
		return
	}

	profile, err := h.orchestrator.GetPublicMerchantProfile(c.Request.Context(), merchantID)
	if err != nil {
		if errors.Is(err, domain.ErrMerchantNotFound) {
			apierrors.NotFound(c, apierrors.ErrCodeResourceNotFound, "Merchant not found")
			return
		}
		if errors.Is(err, domain.ErrMerchantInactive) {
			c.JSON(http.StatusForbidden, gin.H{
				"error":   "merchant_inactive",
				"message": "This merchant is not currently accepting QR payments",
			})
			return
		}
		log.Printf("[ERROR] GetPublicMerchantProfile failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "merchant_verification_unavailable",
			"message": "Unable to verify merchant details right now",
		})
		return
	}

	c.JSON(http.StatusOK, profile)
}

// HandleCreatePublicMerchantPayment initiates a customer-entered checkout payment from a tenant's permanent QR code.
func (h *PaymentHandler) HandleCreatePublicMerchantPayment(c *gin.Context) {
	idemKey := c.GetHeader("Idempotency-Key")
	if idemKey == "" {
		apierrors.BadRequest(c, apierrors.ErrCodeMissingIdempotencyKey, "Idempotency-Key header is required")
		return
	}

	merchantIDStr := c.Param("merchantId")
	merchantID, err := uuid.Parse(merchantIDStr)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, "Merchant ID must be a valid UUID")
		return
	}

	rawData, err := c.GetRawData()
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPayload, "Failed to read request body")
		return
	}

	hash := sha256.Sum256(rawData)
	payloadHash := hex.EncodeToString(hash[:])

	var body CreatePublicMerchantPaymentBody
	if err := json.Unmarshal(rawData, &body); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidJSON, "Request body must be valid JSON")
		return
	}
	if err := binding.Validator.ValidateStruct(&body); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}

	req := &domain.PublicMerchantPaymentRequest{
		IdempotencyKey: idemKey,
		MerchantID:     merchantID,
		Amount:         body.Amount,
		Currency:       body.Currency,
		PaymentMethod:  body.PaymentMethod,
		CustomerNote:   body.CustomerNote,
		CustomerID:     body.CustomerID,
		IPAddress:      c.ClientIP(),
	}

	res, err := h.orchestrator.CreatePublicMerchantPayment(c.Request.Context(), req, payloadHash)
	if err != nil {
		if errors.Is(err, domain.ErrMerchantNotFound) {
			apierrors.NotFound(c, apierrors.ErrCodeResourceNotFound, "Merchant not found")
			return
		}
		if errors.Is(err, domain.ErrMerchantInactive) {
			c.JSON(http.StatusForbidden, gin.H{
				"error":   "merchant_inactive",
				"message": "This merchant is not currently accepting QR payments",
			})
			return
		}
		if errors.Is(err, domain.ErrIdempotencyMismatch) {
			apierrors.Conflict(c, apierrors.ErrCodeIdempotencyMismatch, "The Idempotency-Key was already used with a different payload.")
			return
		}
		if errors.Is(err, domain.ErrRiskBlocked) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodeRiskRejected, "Payment blocked by risk evaluation")
			return
		}
		log.Printf("[ERROR] CreatePublicMerchantPayment failed: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "public_qr_payment_failed",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, res)
}

type SimulateCallbackRequest struct {
	PaymentID             string `json:"paymentId" binding:"required"`
	Status                string `json:"status" binding:"required"` // SUCCESS or FAILED
	Provider              string `json:"provider"`
	ProviderTransactionID string `json:"providerTransactionId"`
}

// HandleSimulateCallback allows test/sandbox environments and integration tests to simulate webhook callbacks
func (h *PaymentHandler) HandleSimulateCallback(c *gin.Context) {
	var req SimulateCallbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}

	paymentID, err := uuid.Parse(req.PaymentID)
	if err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeInvalidPaymentID, "Invalid payment ID UUID")
		return
	}

	statusUpper := strings.ToUpper(req.Status)
	if statusUpper != "SUCCESS" && statusUpper != "FAILED" {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, "status must be SUCCESS or FAILED")
		return
	}

	// Only TEST payments can be simulated: a LIVE payment is resolved by a
	// verified provider callback and nothing else.
	p, err := h.orchestrator.GetPaymentByID(c.Request.Context(), paymentID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
		return
	}
	if !strings.EqualFold(p.Environment, "TEST") {
		c.JSON(http.StatusForbidden, gin.H{"error": "only TEST payments can be simulated"})
		return
	}

	prov := req.Provider
	if prov == "" {
		prov = "telebirr"
	}
	txID := req.ProviderTransactionID
	if txID == "" {
		txID = fmt.Sprintf("tx-sim-%d", time.Now().Unix())
	}

	if err := h.orchestrator.ResolvePaymentStatus(c.Request.Context(), paymentID, statusUpper, prov, txID); err != nil {
		log.Printf("[SIMULATE_CALLBACK] Failed to resolve payment: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":                statusUpper,
		"paymentId":             paymentID.String(),
		"provider":              prov,
		"providerTransactionId": txID,
		"message":               "Payment status resolved successfully via simulated callback",
	})
}

// HandleCallbackHealth provides an operational probe for callback receivers
func (h *PaymentHandler) HandleCallbackHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "healthy",
		"component": "telecom-callback-receiver",
		"telecoms":  []string{"TELEBIRR", "CBE_BIRR", "MPESA", "AWASH_PAY"},
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func getAPIKey(c *gin.Context) string {
	apiKey := c.GetHeader("X-API-Key")
	if apiKey == "" {
		auth := c.GetHeader("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			apiKey = strings.TrimPrefix(auth, "Bearer ")
		}
	}
	return apiKey
}

// HandleGetWalletBalance returns the merchant wallet/ledger balances.
//
// @Summary      Get wallet balance
// @Description  Returns merchant available and pending balances across currencies.
// @Tags         Wallet
// @Produce      json
// @Param        X-API-Key  header  string  true  "API Key"
// @Param        currency   query   string  false "Filter by currency code (e.g. ETB, USD)"
// @Success      200  {object}  domain.WalletBalanceResponse
// @Failure      401  {object}  apierrors.APIError
// @Failure      500  {object}  apierrors.APIError
// @Router       /wallet/balance [get]
func (h *PaymentHandler) HandleGetWalletBalance(c *gin.Context) {
	apiKey := getAPIKey(c)
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key or Authorization Bearer header is required")
		return
	}

	currency := c.Query("currency")

	balance, err := h.orchestrator.GetWalletBalance(c.Request.Context(), apiKey, currency)
	if err != nil {
		if err.Error() == "invalid api key" {
			apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
			return
		}
		log.Printf("[ERROR] GetWalletBalance error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, balance)
}

// HandleGetWalletTransactions returns paginated ledger journal entries for the merchant wallet.
//
// @Summary      Get wallet transactions
// @Description  Returns paginated financial transactions for the authenticated merchant.
// @Tags         Wallet
// @Produce      json
// @Param        X-API-Key        header  string  true  "API Key"
// @Param        currency         query   string  false "Filter by currency code"
// @Param        limit            query   int     false "Limit number of entries (max 100, default 20)"
// @Param        starting_after   query   string  false "Pagination cursor"
// @Success      200  {object}  domain.WalletTransactionsResponse
// @Failure      401  {object}  apierrors.APIError
// @Failure      500  {object}  apierrors.APIError
// @Router       /wallet/transactions [get]
func (h *PaymentHandler) HandleGetWalletTransactions(c *gin.Context) {
	apiKey := getAPIKey(c)
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key or Authorization Bearer header is required")
		return
	}

	currency := c.Query("currency")
	limitStr := c.Query("limit")
	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	cursor := c.Query("starting_after")
	if cursor == "" {
		cursor = c.Query("cursor")
	}

	txns, err := h.orchestrator.GetWalletTransactions(c.Request.Context(), apiKey, currency, limit, cursor)
	if err != nil {
		if err.Error() == "invalid api key" {
			apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
			return
		}
		log.Printf("[ERROR] GetWalletTransactions error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, txns)
}

// HandleFXQuote locks the current exchange rate for an amount, so the payer can
// see the price before paying. Pass the returned lockId as fxLockId when
// creating the payment; a quote funds one payment only and expires.
//
// GET /api/v1/fx/quote?sourceCurrency=KES&targetCurrency=ETB&amount=100000
func (h *PaymentHandler) HandleFXQuote(c *gin.Context) {
	apiKey := getAPIKey(c)
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key or Authorization Bearer header is required")
		return
	}
	var q struct {
		Source string `form:"sourceCurrency" binding:"required,currency"`
		Target string `form:"targetCurrency" binding:"required,currency"`
		Amount int64  `form:"amount" binding:"required,gt=0"`
		// Finds the corridor, whose spread applies.
		PayerCountry string `form:"payerCountry" binding:"required,len=2,alpha"`
	}
	if err := c.ShouldBindQuery(&q); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}
	quote, err := h.orchestrator.QuoteFX(c.Request.Context(), apiKey, q.PayerCountry, q.Source, q.Target, q.Amount)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, quote)
	case err.Error() == "invalid api key":
		apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
	case errors.Is(err, domain.ErrCrossBorderUnavailable):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "cross_border_unavailable", "message": err.Error()})
	case errors.Is(err, domain.ErrNoCorridor):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "corridor_unavailable", "message": "no corridor is available for this payer country and currencies"})
	case errors.Is(err, domain.ErrFXQuote):
		log.Printf("[FX] quote %s->%s failed: %v", q.Source, q.Target, err)
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "fx_quote_unavailable", "message": "no exchange rate is available for this currency pair"})
	default:
		log.Printf("[ERROR] FX quote: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
	}
}
