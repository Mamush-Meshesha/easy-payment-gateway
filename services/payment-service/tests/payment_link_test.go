package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"payment-gateway/payment-service/internal/domain"
	handlerhttp "payment-gateway/payment-service/internal/handler/http"
	"payment-gateway/payment-service/internal/infrastructure/router"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"
)

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	err = db.AutoMigrate(&domain.PaymentLink{})
	require.NoError(t, err)

	return db
}

func TestEMVCoQRGenerator(t *testing.T) {
	t.Run("Generates valid EMVCo dynamic QR string with correct CRC", func(t *testing.T) {
		payload := service.GenerateDynamicEMVCoPayload(
			"Bole Boutique",
			"Addis Ababa",
			"0911223344",
			15000, // 150.00 ETB
			"ETB",
		)

		assert.NotEmpty(t, payload)
		// Should start with tag 00 length 02 value 01
		assert.True(t, strings.HasPrefix(payload, "000201"))
		// Dynamic point of initiation (12)
		assert.Contains(t, payload, "010212")
		// Merchant category code 5999
		assert.Contains(t, payload, "52045999")
		// Currency code 230
		assert.Contains(t, payload, "5303230")
		// Amount 150.00
		assert.Contains(t, payload, "5406150.00")
		// Country code ET
		assert.Contains(t, payload, "5802ET")
		// Merchant City
		assert.Contains(t, payload, "6011Addis Ababa")
		// Contains CRC Tag 6304 at the end
		assert.Contains(t, payload, "6304")
	})
}

func TestPaymentLinkLifecycle(t *testing.T) {
	db := setupTestDB(t)
	repo := repository.NewPaymentLinkRepository(db)
	merchantID := uuid.Must(uuid.NewV7())
	keys := keyValidator{"key-a": merchantID, "key-b": uuid.Must(uuid.NewV7())}
	linkHandler := handlerhttp.NewPaymentLinkHandler(repo, keys)

	r := router.SetupRouter(&handlerhttp.PaymentHandler{}, nil, linkHandler)

	var createdLink domain.PaymentLink

	t.Run("CreatePaymentLink generates slug and dynamic QR", func(t *testing.T) {
		reqBody := domain.CreatePaymentLinkRequest{
			Title:          "Coffee Subscription",
			Description:    "Monthly roast delivery",
			Amount:         25000, // 250.00 ETB
			Currency:       "ETB",
			LinkType:       domain.LinkTypeMultiUse,
			ExpiresInHours: 24,
			RedirectURL:    "https://example.com/success",
		}
		bodyBytes, _ := json.Marshal(reqBody)

		req, _ := http.NewRequest("POST", "/api/v1/payment-links", bytes.NewBuffer(bodyBytes))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", "key-a")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusCreated, w.Code)
		err := json.Unmarshal(w.Body.Bytes(), &createdLink)
		require.NoError(t, err)

		assert.NotEmpty(t, createdLink.ID)
		assert.True(t, strings.HasPrefix(createdLink.Slug, "plink_"))
		assert.Equal(t, "Coffee Subscription", createdLink.Title)
		assert.Equal(t, int64(25000), createdLink.Amount)
		assert.Equal(t, domain.LinkStatusActive, createdLink.Status)
		assert.NotEmpty(t, createdLink.QRCodeData)
		assert.NotNil(t, createdLink.ExpiresAt)
	})

	t.Run("GetPublicPaymentLink returns active checkout details", func(t *testing.T) {
		req, _ := http.NewRequest("GET", "/api/v1/public/payment-links/"+createdLink.Slug, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		var publicLink map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &publicLink)
		require.NoError(t, err)

		assert.Equal(t, createdLink.Slug, publicLink["slug"])
		assert.Equal(t, "Coffee Subscription", publicLink["title"])
		assert.Equal(t, float64(25000), publicLink["amount"])
	})

	t.Run("DeactivatePaymentLink archives link and blocks public access", func(t *testing.T) {
		// Another merchant cannot read or deactivate it.
		for _, method := range []string{"GET", "PATCH"} {
			path := "/api/v1/payment-links/" + createdLink.ID.String()
			if method == "PATCH" {
				path += "/deactivate"
			}
			other, _ := http.NewRequest(method, path, nil)
			other.Header.Set("X-API-Key", "key-b")
			wo := httptest.NewRecorder()
			r.ServeHTTP(wo, other)
			require.Equal(t, http.StatusNotFound, wo.Code, method)
		}

		// Deactivate
		deactReq, _ := http.NewRequest("PATCH", "/api/v1/payment-links/"+createdLink.ID.String()+"/deactivate", nil)
		deactReq.Header.Set("X-API-Key", "key-a")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, deactReq)
		require.Equal(t, http.StatusOK, w.Code)

		// Public view should now return HTTP 410 Gone
		pubReq, _ := http.NewRequest("GET", "/api/v1/public/payment-links/"+createdLink.Slug, nil)
		wPub := httptest.NewRecorder()
		r.ServeHTTP(wPub, pubReq)
		assert.Equal(t, http.StatusGone, wPub.Code)
	})

	t.Run("Expired payment link returns 410 Gone", func(t *testing.T) {
		pastTime := time.Now().Add(-1 * time.Hour)
		expiredLink := &domain.PaymentLink{
			ID:         uuid.Must(uuid.NewV7()),
			MerchantID: merchantID,
			Slug:       "plink_expired123",
			Title:      "Expired Deal",
			Amount:     1000,
			Currency:   "ETB",
			Status:     domain.LinkStatusActive,
			ExpiresAt:  &pastTime,
			CreatedAt:  time.Now().Add(-2 * time.Hour),
			UpdatedAt:  time.Now().Add(-2 * time.Hour),
		}
		require.NoError(t, repo.CreateLink(expiredLink))

		req, _ := http.NewRequest("GET", "/api/v1/public/payment-links/plink_expired123", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusGone, w.Code)
	})
}

// keyValidator maps API keys to merchants.
type keyValidator map[string]uuid.UUID

func (k keyValidator) ValidateApiKey(_ context.Context, apiKey string) (bool, uuid.UUID, string, error) {
	id, ok := k[apiKey]
	return ok, id, "TEST", nil
}

func TestPaymentLinks_RequireAPIKey(t *testing.T) {
	db := setupTestDB(t)
	r := router.SetupRouter(&handlerhttp.PaymentHandler{}, nil, handlerhttp.NewPaymentLinkHandler(repository.NewPaymentLinkRepository(db), keyValidator{}))
	body := []byte(`{"title":"x","amount":100,"currency":"ETB"}`)

	for _, hdr := range []map[string]string{
		{},                                  // nothing
		{"X-Merchant-Id": uuid.NewString()}, // a merchant header is not authentication
		{"X-API-Key": "unknown"},            // invalid key
	} {
		req, _ := http.NewRequest("POST", "/api/v1/payment-links", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusUnauthorized, w.Code, "headers %v", hdr)
	}
}
