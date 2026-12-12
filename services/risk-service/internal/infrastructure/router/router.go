package router

import (
	"payment-gateway/risk-service/internal/handler/http"

	"github.com/gin-gonic/gin"
)

// SetupRouter serves the internal HTTP API (see handler/http).
func SetupRouter(riskHandler *http.RiskHandler) *gin.Engine {
	r := gin.Default()

	api := r.Group("/api/v1/risk")
	{
		api.GET("/rules", riskHandler.ListRules)
		api.POST("/rules", riskHandler.CreateRule)
		api.PATCH("/rules/:id/active", riskHandler.SetRuleActive)
		api.GET("/decisions", riskHandler.ListDecisions)
	}

	return r
}
