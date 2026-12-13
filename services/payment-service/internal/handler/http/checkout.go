package http

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	apierrors "payment-gateway/go-apierrors"
	"payment-gateway/go-schemes"
	"payment-gateway/payment-service/internal/domain"
)

// CheckoutHandler serves the hosted checkout: a merchant (or a QR code) sets a
// price, the payer picks the country to pay from and pays in its currency.
type CheckoutHandler struct {
	orchestrator domain.PaymentOrchestrator
	pageURL      string
}

// NewCheckoutHandler: pageURL is where the payer pages are, e.g. https://pay.example.com.
func NewCheckoutHandler(o domain.PaymentOrchestrator, pageURL string) *CheckoutHandler {
	return &CheckoutHandler{orchestrator: o, pageURL: strings.TrimRight(pageURL, "/")}
}

type CreateCheckoutRequest struct {
	Amount            int64  `json:"amount" binding:"required,gt=0"` // minor units of currency
	Currency          string `json:"currency" binding:"required,currency"`
	MerchantReference string `json:"merchantReference" binding:"required,max=255"`
	CustomerID        string `json:"customerId" binding:"max=255"`
	ReturnURL         string `json:"returnUrl" binding:"omitempty,http_url,max=1024"`
	CancelURL         string `json:"cancelUrl" binding:"omitempty,http_url,max=1024"`
}

type CheckoutCreated struct {
	ID        uuid.UUID `json:"id"`
	URL       string    `json:"url"` // send the payer here
	ExpiresAt time.Time `json:"expiresAt"`
}

func (h *CheckoutHandler) created(c *gin.Context, s *domain.CheckoutSession) {
	c.JSON(http.StatusCreated, CheckoutCreated{ID: s.ID, URL: h.pageURL + "/checkout/s/" + s.ID.String(), ExpiresAt: s.ExpiresAt})
}

// Create makes a checkout for a merchant.
//
// POST /api/v1/checkout/sessions (X-API-Key, Idempotency-Key)
func (h *CheckoutHandler) Create(c *gin.Context) {
	apiKey, idem := getAPIKey(c), c.GetHeader("Idempotency-Key")
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key or Authorization Bearer header is required")
		return
	}
	if idem == "" {
		apierrors.BadRequest(c, apierrors.ErrCodeMissingIdempotencyKey, "Idempotency-Key header is required")
		return
	}
	var req CreateCheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}
	s, err := h.orchestrator.CreateCheckoutSession(c.Request.Context(), &domain.CheckoutSessionRequest{
		APIKey: apiKey, IdempotencyKey: idem, Amount: req.Amount, Currency: req.Currency, MerchantReference: req.MerchantReference,
		CustomerID: req.CustomerID, ReturnURL: req.ReturnURL, CancelURL: req.CancelURL,
	})
	if err != nil {
		h.refuse(c, err)
		return
	}
	h.created(c, s)
}

type CreatePublicCheckoutRequest struct {
	Amount   int64  `json:"amount" binding:"required,gt=0"`
	Currency string `json:"currency" binding:"required,currency"`
	Note     string `json:"customerNote" binding:"max=140"`
}

// CreatePublic makes a checkout for a payer who scanned a merchant's QR code.
//
// POST /api/v1/checkout/merchants/:merchantId/sessions (Idempotency-Key)
func (h *CheckoutHandler) CreatePublic(c *gin.Context) {
	merchantID, err := uuid.Parse(c.Param("merchantId"))
	idem := c.GetHeader("Idempotency-Key")
	if err != nil || idem == "" {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, "A merchant ID and an Idempotency-Key header are required")
		return
	}
	var req CreatePublicCheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}
	reference := "QR"
	if note := strings.TrimSpace(req.Note); note != "" {
		reference += " " + note
	}
	s, err := h.orchestrator.CreateCheckoutSession(c.Request.Context(), &domain.CheckoutSessionRequest{
		// A payer's key must not meet one of the merchant's own.
		MerchantID: merchantID, IdempotencyKey: "qr:" + idem, Amount: req.Amount, Currency: req.Currency, MerchantReference: reference,
	})
	if err != nil {
		h.refuse(c, err)
		return
	}
	h.created(c, s)
}

// CheckoutPaymentView is the payment of a checkout, as its payer sees it.
type CheckoutPaymentView struct {
	ID                 uuid.UUID           `json:"id"`
	Status             domain.PaymentState `json:"status"`
	Amount             int64               `json:"amount"`
	Currency           string              `json:"currency"`
	Country            string              `json:"country"`
	Method             string              `json:"method"`
	MethodName         string              `json:"methodName,omitempty"`
	SettlementAmount   int64               `json:"settlementAmount,omitempty"`
	SettlementCurrency string              `json:"settlementCurrency,omitempty"`
	FxRate             string              `json:"fxRate,omitempty"`
	CheckoutURL        string              `json:"checkoutUrl,omitempty"` // where the payer finishes it
}

// schemeNames are the names in the catalog. A scheme added later shows its code.
var schemeNames = func() map[string]string {
	out := map[string]string{}
	for _, s := range schemes.All() {
		out[s.Code] = s.Name
	}
	return out
}()

func viewPayment(p *domain.Payment) *CheckoutPaymentView {
	if p == nil {
		return nil
	}
	method := p.Scheme
	if method == "" {
		method = p.PaymentMethod
	}
	return &CheckoutPaymentView{ID: p.ID, Status: p.Status, Amount: p.Amount, Currency: p.Currency, Country: p.PayerCountry, Method: method, MethodName: schemeNames[method],
		SettlementAmount: p.SettlementAmount, SettlementCurrency: p.SettlementCurrency, FxRate: p.FxRate, CheckoutURL: p.CheckoutURL}
}

// CheckoutSessionView is a checkout as its payer sees it.
type CheckoutSessionView struct {
	ID           uuid.UUID            `json:"id"`
	Environment  string               `json:"environment"`
	MerchantName string               `json:"merchantName"`
	Amount       int64                `json:"amount"`
	Currency     string               `json:"currency"`
	ReturnURL    string               `json:"returnUrl,omitempty"`
	CancelURL    string               `json:"cancelUrl,omitempty"`
	Ended        bool                 `json:"ended"` // it can no longer be paid
	Countries    []domain.PayerOption `json:"countries,omitempty"`
	Payment      *CheckoutPaymentView `json:"payment,omitempty"` // the last one
}

// Get returns the checkout to its payer.
//
// GET /api/v1/checkout/sessions/:id
func (h *CheckoutHandler) Get(c *gin.Context) {
	id, ok := sessionID(c)
	if !ok {
		return
	}
	v, err := h.orchestrator.GetCheckout(c.Request.Context(), id)
	if err != nil {
		h.refuse(c, err)
		return
	}
	c.JSON(http.StatusOK, CheckoutSessionView{ID: id, Environment: v.Session.Environment, MerchantName: v.MerchantName, Amount: v.Session.Amount, Currency: v.Session.Currency,
		ReturnURL: v.Session.ReturnURL, CancelURL: v.Session.CancelURL, Ended: v.Ended, Countries: v.Options, Payment: viewPayment(v.Payment)})
}

type CheckoutQuoteRequest struct {
	Country  string `json:"country" binding:"required,len=2"`
	Currency string `json:"currency" binding:"required,currency"`
	Method   string `json:"method" binding:"required,max=50"`
}

// CheckoutQuote is the price for the payer. What the merchant pays is not in it.
type CheckoutQuote struct {
	QuoteID       uuid.UUID             `json:"quoteId"`
	Amount        int64                 `json:"amount"`
	Currency      string                `json:"currency"`
	FxRate        string                `json:"fxRate,omitempty"`
	OfficialRates []domain.OfficialRate `json:"officialRates,omitempty"`
	PayerDetails  []string              `json:"payerDetails"` // what the law wants to know about the payer
	ExpiresAt     time.Time             `json:"expiresAt"`
	ExpiresIn     int64                 `json:"expiresIn"` // seconds, for a clock that is wrong
}

// Quote prices the checkout for a country and a way to pay.
//
// POST /api/v1/checkout/sessions/:id/quotes
func (h *CheckoutHandler) Quote(c *gin.Context) {
	id, ok := sessionID(c)
	if !ok {
		return
	}
	var req CheckoutQuoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}
	q, err := h.orchestrator.QuoteCheckout(c.Request.Context(), id, domain.PayerChoice{Country: req.Country, Currency: req.Currency, Method: req.Method})
	if err != nil {
		h.refuse(c, err)
		return
	}
	details := q.PayerDetails
	if details == nil {
		details = []string{}
	}
	c.JSON(http.StatusCreated, CheckoutQuote{QuoteID: q.ID, Amount: q.PayerAmount, Currency: q.PayerCurrency, FxRate: q.FxRate, OfficialRates: q.OfficialRates,
		PayerDetails: details, ExpiresAt: q.ExpiresAt, ExpiresIn: int64(time.Until(q.ExpiresAt).Seconds())})
}

type CheckoutPayRequest struct {
	QuoteID uuid.UUID           `json:"quoteId" binding:"required"`
	Phone   string              `json:"phone" binding:"required,max=30"`
	Payer   domain.PayerDetails `json:"payer"`
}

// Pay makes the payment of a quote and asks the payer's phone for it.
//
// POST /api/v1/checkout/sessions/:id/payments
func (h *CheckoutHandler) Pay(c *gin.Context) {
	id, ok := sessionID(c)
	if !ok {
		return
	}
	var req CheckoutPayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}
	p, err := h.orchestrator.PayCheckout(c.Request.Context(), id, &domain.CheckoutPayment{QuoteID: req.QuoteID, Phone: req.Phone, Payer: req.Payer, IPAddress: c.ClientIP()})
	if err != nil {
		h.refuse(c, err)
		return
	}
	c.JSON(http.StatusOK, viewPayment(p))
}

func sessionID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierrors.NotFound(c, apierrors.ErrCodeResourceNotFound, domain.ErrCheckoutNotFound.Error())
	}
	return id, err == nil
}

func (h *CheckoutHandler) refuse(c *gin.Context, err error) {
	say := func(status int, code string) { c.JSON(status, gin.H{"error": code, "message": err.Error()}) }
	switch {
	case errors.Is(err, domain.ErrInvalidAPIKey):
		apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
	case errors.Is(err, domain.ErrIdempotencyMismatch):
		apierrors.Conflict(c, apierrors.ErrCodeIdempotencyMismatch, "The Idempotency-Key was already used for another checkout.")
	case errors.Is(err, domain.ErrCheckoutNotFound), errors.Is(err, domain.ErrMerchantNotFound):
		apierrors.NotFound(c, apierrors.ErrCodeResourceNotFound, err.Error())
	case errors.Is(err, domain.ErrMerchantInactive):
		say(http.StatusForbidden, "merchant_inactive")
	case errors.Is(err, domain.ErrCheckoutEnded):
		say(http.StatusGone, "checkout_ended")
	case errors.Is(err, domain.ErrPaymentNotPayable):
		say(http.StatusConflict, "payment_not_payable")
	case errors.Is(err, domain.ErrPayerOption):
		say(http.StatusUnprocessableEntity, "payer_option_unavailable")
	case errors.Is(err, domain.ErrPhone):
		say(http.StatusUnprocessableEntity, "phone_invalid")
	default:
		log.Printf("[CHECKOUT] refused: %v", err)
		if !quoteRefused(c, err) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "checkout_unavailable", "message": "This is not possible at the moment. Try again."})
		}
	}
}
