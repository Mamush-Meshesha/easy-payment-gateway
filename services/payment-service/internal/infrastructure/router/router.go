package router

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	handlerhttp "payment-gateway/payment-service/internal/handler/http"

	money "payment-gateway/go-money"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// registerValidators adds the `currency` binding tag: an ISO 4217 code that the
// gateway can convert (packages/go-money). Unknown codes are rejected with 400.
func registerValidators() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		_ = v.RegisterValidation("currency", func(fl validator.FieldLevel) bool {
			return money.IsSupported(fl.Field().String())
		})
	}
}

func SetupRouter(paymentHandler *handlerhttp.PaymentHandler, checkoutHandler *handlerhttp.CheckoutHandler, linkHandlers ...*handlerhttp.PaymentLinkHandler) *gin.Engine {
	registerValidators()
	r := gin.Default()

	// ── Health ──────────────────────────────────────────────────────────────
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "payment-service"})
	})

	// ── Metrics (Prometheus scrape endpoint is wired in main.go via observability) ──

	// ── API Docs ────────────────────────────────────────────────────────────
	// Serves the raw OpenAPI spec and a simple Swagger UI redirect.
	// The spec file is resolved relative to the monorepo root.
	r.GET("/api-docs/openapi.yaml", func(c *gin.Context) {
		specPath := resolveSpecPath()
		if _, err := os.Stat(specPath); os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "OpenAPI spec not found"})
			return
		}
		c.Header("Content-Type", "application/yaml")
		c.File(specPath)
	})

	// Redirects to Swagger UI (petstore-style) with our spec pre-loaded.
	// In production, replace this with a self-hosted Swagger UI deployment.
	r.GET("/api-docs", func(c *gin.Context) {
		specURL := c.Request.Host + "/api-docs/openapi.yaml"
		swaggerUIURL := "https://petstore.swagger.io/?url=http://" + specURL
		c.Redirect(http.StatusTemporaryRedirect, swaggerUIURL)
	})

	// ── Payment API v1 ──────────────────────────────────────────────────────
	api := r.Group("/api/v1")
	{
		api.POST("/payments", paymentHandler.HandleCreatePayment)
		api.GET("/payments/:id", paymentHandler.HandleGetPayment)
		api.POST("/payments/:id/refund", paymentHandler.HandleRefundPayment)

		// ── Wallet & Ledger Balance API ──
		api.GET("/wallet/balance", paymentHandler.HandleGetWalletBalance)
		api.GET("/wallet/transactions", paymentHandler.HandleGetWalletTransactions)
		api.GET("/balance", paymentHandler.HandleGetWalletBalance)

		// ── Cross-border ──
		api.POST("/quotes", paymentHandler.HandleCreateQuote)
		api.GET("/fx/quote", paymentHandler.HandleFXQuote)

		// ── Inbound Telecom Callbacks & Simulation ──
		callbacks := api.Group("/payments/callbacks")
		{
			callbacks.GET("/health", paymentHandler.HandleCallbackHealth)
			callbacks.POST("/:provider", paymentHandler.HandleProviderCallback)
			// Test-only: resolves TEST payments without a provider. Off unless
			// explicitly enabled, so a missing setting can never expose it.
			if os.Getenv("ENABLE_CALLBACK_SIMULATOR") == "true" {
				callbacks.POST("/simulate", paymentHandler.HandleSimulateCallback)
			}
		}

		checkout := api.Group("/checkout")
		{
			checkout.GET("/payments/:id", paymentHandler.HandleGetPublicPayment)
			checkout.POST("/payments/:id/process", paymentHandler.HandleProcessPublicPayment)
			checkout.GET("/merchants/:merchantId", paymentHandler.HandleGetPublicMerchant)
			checkout.POST("/merchants/:merchantId/payments", paymentHandler.HandleCreatePublicMerchantPayment)
			if checkoutHandler != nil {
				checkout.POST("/merchants/:merchantId/sessions", checkoutHandler.CreatePublic)
				checkout.POST("/sessions", checkoutHandler.Create)
				checkout.GET("/sessions/:id", checkoutHandler.Get)
				checkout.POST("/sessions/:id/quotes", checkoutHandler.Quote)
				checkout.POST("/sessions/:id/payments", checkoutHandler.Pay)
			}
		}

		// ── Payment Links & QR Codes ──
		if len(linkHandlers) > 0 && linkHandlers[0] != nil {
			linkHandler := linkHandlers[0]
			paymentLinks := api.Group("/payment-links")
			{
				paymentLinks.POST("", linkHandler.CreatePaymentLink)
				paymentLinks.GET("", linkHandler.ListPaymentLinks)
				paymentLinks.GET("/:id", linkHandler.GetPaymentLinkByID)
				paymentLinks.PATCH("/:id/deactivate", linkHandler.DeactivatePaymentLink)
			}
			api.GET("/public/payment-links/:slug", linkHandler.GetPublicPaymentLink)
		}
	}

	return r
}

// resolveSpecPath finds the openapi.yaml file relative to the monorepo root.
// Works regardless of the working directory the binary is invoked from.
func resolveSpecPath() string {
	// Try environment variable override first (useful in Docker)
	if envPath := os.Getenv("OPENAPI_SPEC_PATH"); envPath != "" {
		return envPath
	}

	// Walk up from this source file to find docs/openapi.yaml
	_, filename, _, _ := runtime.Caller(0)
	// filename = .../services/payment-service/internal/infrastructure/router/router.go
	// We need 5 levels up to reach the monorepo root
	base := filepath.Dir(filename)
	for i := 0; i < 5; i++ {
		base = filepath.Dir(base)
	}
	return filepath.Join(base, "docs", "openapi.yaml")
}
