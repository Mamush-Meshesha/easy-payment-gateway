package http

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	apierrors "payment-gateway/go-apierrors"
	"payment-gateway/payment-service/internal/domain"
)

type CreateQuoteRequest struct {
	Amount             int64  `json:"amount" binding:"required,gt=0"`
	Currency           string `json:"currency" binding:"required,currency"`
	PaymentMethod      string `json:"paymentMethod" binding:"required_without=SettlementCurrency,max=100"`
	PayerCountry       string `json:"payerCountry" binding:"omitempty,len=2"` // ISO 3166-1 alpha-2; required for cross-border
	SettlementCurrency string `json:"settlementCurrency" binding:"omitempty,currency"`
}

// QuoteResponse: amounts are minor units of the currency they belong to.
type QuoteResponse struct {
	QuoteID          uuid.UUID `json:"quoteId"`
	PayerAmount      int64     `json:"payerAmount"`
	PayerCurrency    string    `json:"payerCurrency"`
	MerchantAmount   int64     `json:"merchantAmount"` // credited, after the fee
	MerchantCurrency string    `json:"merchantCurrency"`
	Fee              int64     `json:"fee"`           // in payerCurrency, with tax
	Tax              int64     `json:"tax,omitempty"` // the part of fee that is tax
	// Cross-border only. fxMargin is in merchantCurrency and already in fxRate.
	FxRate     string `json:"fxRate,omitempty"`
	FxPivot    string `json:"fxPivot,omitempty"` // no direct rate: the currency it was priced through
	FxMargin   int64  `json:"fxMargin,omitempty"`
	CorridorID string `json:"corridorId,omitempty"`
	// Where the law of a country on the corridor wants the official rate shown.
	OfficialRates []domain.OfficialRate `json:"officialRates,omitempty"`
	ExpiresAt     time.Time             `json:"expiresAt"`
}

// quoteErrors are the refusals a merchant can act on, with their codes.
var quoteErrors = []struct {
	err  error
	code string
}{
	{domain.ErrQuoteInvalid, "quote_invalid"},
	{domain.ErrQuoteMismatch, "quote_mismatch"},
	{domain.ErrNoPrice, "price_unavailable"},
	{domain.ErrAmountTooSmall, "amount_too_small"},
	{domain.ErrBelowCost, "amount_too_small"},
	{domain.ErrCostUnknown, "price_unavailable"},
	{domain.ErrMethodNotEnabled, "method_not_enabled"},
	{domain.ErrRailRefused, "method_not_available"},
	{domain.ErrNoCorridor, "corridor_unavailable"},
	{domain.ErrFXQuote, "fx_quote_unavailable"},
	{domain.ErrCrossBorderUnavailable, "cross_border_unavailable"},
}

// complianceRefused answers a compliance refusal with 422; false for any other error.
func complianceRefused(c *gin.Context, err error) bool {
	var r *domain.ComplianceRefusal
	if !errors.As(err, &r) {
		return false
	}
	body := gin.H{"error": r.Code, "message": r.Message}
	if len(r.Missing) > 0 {
		body["missing"] = r.Missing
	}
	c.JSON(http.StatusUnprocessableEntity, body)
	return true
}

// quoteRefused answers a known refusal with 422; false for any other error.
func quoteRefused(c *gin.Context, err error) bool {
	if complianceRefused(c, err) {
		return true
	}
	for _, e := range quoteErrors {
		if errors.Is(err, e.err) {
			message := e.err.Error()
			if e.err == domain.ErrQuoteMismatch {
				message = err.Error() // names the field
			}
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": e.code, "message": message})
			return true
		}
	}
	return false
}

// HandleCreateQuote prices a payment: fee, exchange rate and what the merchant
// is credited, fixed until expiresAt. Pass quoteId to POST /payments.
//
// POST /api/v1/quotes
func (h *PaymentHandler) HandleCreateQuote(c *gin.Context) {
	apiKey := getAPIKey(c)
	if apiKey == "" {
		apierrors.Unauthorized(c, apierrors.ErrCodeMissingAPIKey, "X-API-Key or Authorization Bearer header is required")
		return
	}
	var req CreateQuoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
		return
	}
	q, err := h.orchestrator.CreateQuote(c.Request.Context(), &domain.QuoteRequest{
		APIKey: apiKey, Amount: req.Amount, Currency: req.Currency, PaymentMethod: req.PaymentMethod,
		PayerCountry: req.PayerCountry, SettlementCurrency: req.SettlementCurrency,
	})
	switch {
	case err == nil:
		c.JSON(http.StatusCreated, QuoteResponse{
			QuoteID: q.ID, PayerAmount: q.PayerAmount, PayerCurrency: q.PayerCurrency,
			MerchantAmount: q.MerchantAmount, MerchantCurrency: q.MerchantCurrency, Fee: q.FeeAmount, Tax: q.TaxAmount,
			FxRate: q.FxRate, FxPivot: q.FxPivot, FxMargin: q.FxMargin, CorridorID: q.CorridorID, OfficialRates: q.OfficialRates, ExpiresAt: q.ExpiresAt,
		})
	case errors.Is(err, domain.ErrInvalidAPIKey):
		apierrors.Unauthorized(c, apierrors.ErrCodeInvalidAPIKey, "The provided API key is invalid or has been revoked")
	case errors.Is(err, domain.ErrPayerCountryRequired):
		apierrors.BadRequest(c, apierrors.ErrCodeValidationFailed, err.Error())
	default:
		log.Printf("[QUOTE] refused: %v", err)
		if !quoteRefused(c, err) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "The quote could not be made. Try again."})
		}
	}
}
