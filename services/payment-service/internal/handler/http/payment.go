package http

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	apierrors "payment-gateway/go-apierrors"
	"payment-gateway/payment-service/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
)

type PaymentHandler struct {
	orchestrator domain.PaymentOrchestrator
}

func NewPaymentHandler(orchestrator domain.PaymentOrchestrator) *PaymentHandler {
	return &PaymentHandler{orchestrator: orchestrator}
}

type CreatePaymentRequest struct {
	MerchantReference string    `json:"merchantReference" binding:"required"`
	Amount            int64     `json:"amount" binding:"required,gt=0"`
	Currency          string    `json:"currency" binding:"required,len=3"`
	CustomerID        string    `json:"customerId"`
	IPAddress         string    `json:"ipAddress"`
	PaymentMethod     string    `json:"paymentMethod" binding:"required"`
	ProviderID        uuid.UUID `json:"providerId" binding:"required"`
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
		IdempotencyKey:    idemKey,
		APIKey:            apiKey,
		MerchantReference: req.MerchantReference,
		Amount:            req.Amount,
		Currency:          req.Currency,
		CustomerID:        req.CustomerID,
		IPAddress:         req.IPAddress,
		PaymentMethod:     req.PaymentMethod,
		ProviderID:        req.ProviderID,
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
		log.Printf("[ERROR] ProcessPayment internal error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": err.Error()})
		return
	}

	// Map internal state to HTTP status codes
	switch res.Status {
	case domain.StateSucceeded:
		c.JSON(http.StatusOK, res)
	case domain.StateFailed:
		c.JSON(http.StatusUnprocessableEntity, res)
	case domain.StateCreated, domain.StateInitiated, domain.StateProcessing, domain.StatePending, domain.StateUnknown, domain.StateCompletionPending, domain.StateRequiresAction:
		c.JSON(http.StatusAccepted, res)
	default:
		c.JSON(http.StatusOK, res)
	}
}

type RefundPaymentRequest struct {
	Amount int64  `json:"amount" binding:"required,gt=0"`
	Reason string `json:"reason"`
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
		if errors.Is(err, domain.ErrOptimisticLockFailed) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodeRefundExceedsAmount, "Refund amount exceeds the remaining refundable amount for this payment")
			return
		}
		if errors.Is(err, domain.ErrInvalidState) {
			apierrors.UnprocessableEntity(c, apierrors.ErrCodePaymentNotRefundable, "Payment is not in a refundable state")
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
// @Description  Retrieves full payment details by UUID.
// @Tags         Payments
// @Produce      json
// @Param        id  path  string  true  "Payment ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  apierrors.APIError
// @Failure      404  {object}  apierrors.APIError
// @Router       /payments/{id} [get]
func (h *PaymentHandler) HandleGetPayment(c *gin.Context) {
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

	var provIDStr *string
	if payment.ProviderID != nil {
		s := payment.ProviderID.String()
		provIDStr = &s
	}

	c.JSON(http.StatusOK, gin.H{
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
	})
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

	merchantName, err := h.orchestrator.GetMerchantName(c.Request.Context(), payment.MerchantID)
	if err != nil || merchantName == "" {
		merchantName = "Secure Merchant" // Fallback only if merchant service is completely unavailable
	}

	allowedMethods, err := h.orchestrator.GetAllowedPaymentMethods(c.Request.Context(), payment.MerchantID)
	if err != nil || len(allowedMethods) == 0 {
		// Fallback to legacy behavior if config is missing
		allowedMethods = []string{"CARD"}
	}

	// Return only public-safe fields for the checkout page
	c.JSON(http.StatusOK, gin.H{
		"id":                    payment.ID.String(),
		"amount":                payment.Amount,
		"currency":              payment.Currency,
		"status":                string(payment.Status),
		"merchantName":          merchantName,
		"paymentMethod":         payment.PaymentMethod,
		"allowedPaymentMethods": allowedMethods,
	})
}

type ProcessPublicPaymentBody struct {
	PaymentMethod string `json:"paymentMethod"`
	PhoneNumber   string `json:"phoneNumber"`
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
		IPAddress:     c.ClientIP(),
	}

	res, err := h.orchestrator.ProcessPublicPayment(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, domain.ErrPaymentNotFound) {
			apierrors.NotFound(c, apierrors.ErrCodePaymentNotFound, "No payment found with the provided ID")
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

// TelebirrCallbackPayload represents the inbound webhook from Telebirr
type TelebirrCallbackPayload struct {
	Msisdn        string      `json:"msisdn"`
	OutTradeNo    string      `json:"outTradeNo"`
	TotalAmount   interface{} `json:"totalAmount"`
	TradeDate     interface{} `json:"tradeDate"`
	TradeNo       string      `json:"tradeNo"`
	TradeStatus   string      `json:"tradeStatus"`
	TransactionNo string      `json:"transactionNo"`
	Sign          string      `json:"sign"`
	SignType      string      `json:"sign_type"`
}

// HandleTelebirrCallback processes asynchronous payment outcome notifications from Telebirr
func (h *PaymentHandler) HandleTelebirrCallback(c *gin.Context) {
	var payload TelebirrCallbackPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		log.Printf("[TELEBIRR_CALLBACK] Failed to parse JSON payload: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid payload format"})
		return
	}

	tradeNo := payload.TradeNo
	if tradeNo == "" {
		tradeNo = payload.TransactionNo
	}
	log.Printf("[TELEBIRR_CALLBACK] Received notification: OutTradeNo=%s, TradeNo=%s, Status=%s", payload.OutTradeNo, tradeNo, payload.TradeStatus)

	paymentID, err := uuid.Parse(payload.OutTradeNo)
	if err != nil {
		log.Printf("[TELEBIRR_CALLBACK] Invalid outTradeNo UUID: %s", payload.OutTradeNo)
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "invalid outTradeNo UUID"})
		return
	}

	// Telebirr successful statuses: "Completed", "SUCCESS", "2"
	statusUpper := strings.ToUpper(payload.TradeStatus)
	isSuccess := statusUpper == "COMPLETED" || statusUpper == "SUCCESS" || statusUpper == "2"

	targetStatus := "FAILED"
	if isSuccess {
		targetStatus = "SUCCESS"
	}

	telebirrProvID := "telebirr"
	if err := h.orchestrator.ResolvePaymentStatus(c.Request.Context(), paymentID, targetStatus, telebirrProvID, tradeNo); err != nil {
		log.Printf("[TELEBIRR_CALLBACK] Failed to resolve payment status for %s: %v", paymentID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "msg": "internal resolution error"})
		return
	}

	log.Printf("[TELEBIRR_CALLBACK] Successfully resolved payment %s to %s", paymentID, targetStatus)
	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"msg":  "success",
	})
}

// CbebirrCallbackPayload represents the inbound webhook from CBE Birr
type CbebirrCallbackPayload struct {
	OrderId          string      `json:"orderId"`
	CbeTransactionId string      `json:"cbeTransactionId"`
	Amount           interface{} `json:"amount"`
	Currency         string      `json:"currency"`
	Status           string      `json:"status"`
	Signature        string      `json:"signature"`
}

// HandleCbebirrCallback processes asynchronous payment outcome notifications from CBE Birr
func (h *PaymentHandler) HandleCbebirrCallback(c *gin.Context) {
	var payload CbebirrCallbackPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		log.Printf("[CBE_CALLBACK] Failed to parse JSON payload: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"resultCode": "1", "resultMsg": "invalid payload format"})
		return
	}

	log.Printf("[CBE_CALLBACK] Received notification: OrderId=%s, CbeTxId=%s, Status=%s", payload.OrderId, payload.CbeTransactionId, payload.Status)

	paymentID, err := uuid.Parse(payload.OrderId)
	if err != nil {
		log.Printf("[CBE_CALLBACK] Invalid orderId UUID: %s", payload.OrderId)
		c.JSON(http.StatusBadRequest, gin.H{"resultCode": "1", "resultMsg": "invalid orderId"})
		return
	}

	statusUpper := strings.ToUpper(payload.Status)
	isSuccess := statusUpper == "SUCCESS" || statusUpper == "COMPLETED"

	targetStatus := "FAILED"
	if isSuccess {
		targetStatus = "SUCCESS"
	}

	cbeProvID := "cbebirr"
	if err := h.orchestrator.ResolvePaymentStatus(c.Request.Context(), paymentID, targetStatus, cbeProvID, payload.CbeTransactionId); err != nil {
		log.Printf("[CBE_CALLBACK] Failed to resolve payment status for %s: %v", paymentID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"resultCode": "1", "resultMsg": "internal error"})
		return
	}

	log.Printf("[CBE_CALLBACK] Successfully resolved payment %s to %s", paymentID, targetStatus)
	c.JSON(http.StatusOK, gin.H{
		"resultCode": "0",
		"resultMsg":  "SUCCESS",
	})
}

// MpesaCallbackPayload represents the inbound STK Push callback from Safaricom Daraja
type MpesaCallbackPayload struct {
	PaymentID string `json:"paymentId,omitempty"` // For testing / enriched simulation
	Body      struct {
		StkCallback struct {
			MerchantRequestID string      `json:"MerchantRequestID"`
			CheckoutRequestID string      `json:"CheckoutRequestID"`
			ResultCode        interface{} `json:"ResultCode"`
			ResultDesc        string      `json:"ResultDesc"`
			CallbackMetadata  *struct {
				Item []struct {
					Name  string      `json:"Name"`
					Value interface{} `json:"Value"`
				} `json:"Item"`
			} `json:"CallbackMetadata"`
		} `json:"stkCallback"`
	} `json:"Body"`
}

// HandleMpesaCallback processes asynchronous payment outcome notifications from Safaricom Ethiopia M-PESA
func (h *PaymentHandler) HandleMpesaCallback(c *gin.Context) {
	var payload MpesaCallbackPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		log.Printf("[MPESA_CALLBACK] Failed to parse JSON payload: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"ResultCode": 1, "ResultDesc": "invalid payload format"})
		return
	}

	stk := payload.Body.StkCallback
	log.Printf("[MPESA_CALLBACK] Received notification: CheckoutRequestID=%s, MerchantRequestID=%s, ResultCode=%v, Desc=%s",
		stk.CheckoutRequestID, stk.MerchantRequestID, stk.ResultCode, stk.ResultDesc)

	// 1. Resolve Payment ID from query param, payload, or request ID
	paymentIDStr := c.Query("payment_id")
	if paymentIDStr == "" {
		paymentIDStr = c.Query("id")
	}
	if paymentIDStr == "" {
		paymentIDStr = payload.PaymentID
	}
	if paymentIDStr == "" {
		paymentIDStr = stk.MerchantRequestID
	}

	paymentID, err := uuid.Parse(paymentIDStr)
	if err != nil {
		log.Printf("[MPESA_CALLBACK] Failed to resolve valid payment UUID: '%s'", paymentIDStr)
		c.JSON(http.StatusBadRequest, gin.H{"ResultCode": 1, "ResultDesc": "missing or invalid payment ID"})
		return
	}

	// 2. Parse ResultCode: 0 is SUCCESS
	resultCodeStr := fmt.Sprintf("%v", stk.ResultCode)
	isSuccess := resultCodeStr == "0"

	targetStatus := "FAILED"
	if isSuccess {
		targetStatus = "SUCCESS"
	}

	// 3. Extract M-Pesa Receipt Number from metadata if available
	receiptNumber := stk.CheckoutRequestID
	if stk.CallbackMetadata != nil {
		for _, item := range stk.CallbackMetadata.Item {
			if strings.EqualFold(item.Name, "MpesaReceiptNumber") {
				if strVal := fmt.Sprintf("%v", item.Value); strVal != "" && strVal != "<nil>" {
					receiptNumber = strVal
				}
				break
			}
		}
	}
	if receiptNumber == "" {
		receiptNumber = fmt.Sprintf("mpesa-tx-%d", time.Now().Unix())
	}

	mpesaProvID := "mpesa"
	if err := h.orchestrator.ResolvePaymentStatus(c.Request.Context(), paymentID, targetStatus, mpesaProvID, receiptNumber); err != nil {
		log.Printf("[MPESA_CALLBACK] Failed to resolve payment status for %s: %v", paymentID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "internal resolution error"})
		return
	}

	log.Printf("[MPESA_CALLBACK] Successfully resolved payment %s to %s (Receipt: %s)", paymentID, targetStatus, receiptNumber)
	c.JSON(http.StatusOK, gin.H{
		"ResultCode": 0,
		"ResultDesc": "Accepted",
	})
}

type SimulateCallbackRequest struct {
	PaymentID              string `json:"paymentId" binding:"required"`
	Status                 string `json:"status" binding:"required"` // SUCCESS or FAILED
	Provider               string `json:"provider"`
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

