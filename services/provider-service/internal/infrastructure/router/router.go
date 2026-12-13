package router

import (
	"payment-gateway/provider-service/internal/handler/http"

	"github.com/gin-gonic/gin"
)

// SetupRouter mounts the provider API. mpesaResults may be nil (M-Pesa results
// not accepted).
func SetupRouter(providerHandler *http.ProviderHandler, mpesaResults *http.MPesaResultHandler) *gin.Engine {
	r := gin.Default()

	v1 := r.Group("/api/v1")
	{
		providers := v1.Group("/providers")
		{
			providers.POST("", providerHandler.CreateProvider)
			providers.GET("", providerHandler.ListProviders)
			providers.GET("/:id", providerHandler.GetProvider)
			if mpesaResults != nil {
				providers.POST("/callbacks/mpesa/result", mpesaResults.HandleResult)
				providers.POST("/callbacks/mpesa/timeout", mpesaResults.HandleTimeout)
			}
		}
	}

	return r
}
