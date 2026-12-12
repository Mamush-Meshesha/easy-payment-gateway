package http

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	apierrors "payment-gateway/go-apierrors"
	"payment-gateway/risk-service/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// This HTTP API is internal (the gateway does not route /api/v1/risk). Its
// callers authenticate the user first: admin-service for rules (X-Actor-Id is
// the admin), dashboard-service for one merchant's decisions.

const (
	defaultDecisionLimit = 25
	maxDecisionLimit     = 100
)

type RiskHandler struct {
	service domain.RiskService
}

func NewRiskHandler(service domain.RiskService) *RiskHandler {
	return &RiskHandler{service: service}
}

func internalError(c *gin.Context, what string, err error) {
	log.Printf("[ERROR] %s: %v", what, err)
	apierrors.InternalError(c, c.GetHeader("X-Trace-Id"))
}

func actor(c *gin.Context) (string, bool) {
	a := strings.TrimSpace(c.GetHeader("X-Actor-Id"))
	if a == "" || len(a) > 64 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "X-Actor-Id is required"})
		return "", false
	}
	return a, true
}

// ListRules: every rule, active or not.
func (h *RiskHandler) ListRules(c *gin.Context) {
	rules, err := h.service.ListRules(c.Request.Context())
	if err != nil {
		internalError(c, "ListRules", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"rules": rules})
}

type createRuleBody struct {
	Name           string               `json:"name"`
	Priority       int                  `json:"priority"`
	Condition      domain.RuleCondition `json:"condition"`
	Action         domain.RiskAction    `json:"action"`
	StopProcessing bool                 `json:"stopProcessing"`
}

func (h *RiskHandler) CreateRule(c *gin.Context) {
	who, ok := actor(c)
	if !ok {
		return
	}
	var body createRuleBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_rule", "message": "Body must be a JSON rule"})
		return
	}
	rule := &domain.RiskRule{
		Name: body.Name, Priority: body.Priority, Condition: body.Condition,
		Action: body.Action, StopProcessing: body.StopProcessing, CreatedBy: who,
	}
	if err := h.service.CreateRule(c.Request.Context(), rule); err != nil {
		if errors.Is(err, domain.ErrInvalidRule) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_rule", "message": err.Error()})
			return
		}
		internalError(c, "CreateRule", err)
		return
	}
	c.JSON(http.StatusCreated, rule)
}

func (h *RiskHandler) SetRuleActive(c *gin.Context) {
	who, ok := actor(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "Rule not found"})
		return
	}
	var body struct {
		Active *bool `json:"active"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Active == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "active must be true or false"})
		return
	}
	rule, err := h.service.SetRuleActive(c.Request.Context(), id, *body.Active, who)
	if errors.Is(err, domain.ErrRuleNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found", "message": "Rule not found"})
		return
	}
	if err != nil {
		internalError(c, "SetRuleActive", err)
		return
	}
	c.JSON(http.StatusOK, rule)
}

// ListDecisions: one merchant's decisions in one environment. Both are
// required, so a missing scope never widens to every merchant.
func (h *RiskHandler) ListDecisions(c *gin.Context) {
	merchantID, err := uuid.Parse(c.Query("merchantId"))
	env := c.Query("environment")
	if err != nil || (env != "TEST" && env != "LIVE") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "merchantId and environment (TEST or LIVE) are required"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultDecisionLimit)))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit < 1 || limit > maxDecisionLimit {
		limit = defaultDecisionLimit
	}
	if offset < 0 {
		offset = 0
	}
	page, err := h.service.ListDecisions(c.Request.Context(), domain.DecisionQuery{MerchantID: merchantID, Environment: env, Limit: limit, Offset: offset})
	if err != nil {
		internalError(c, "ListDecisions", err)
		return
	}
	c.JSON(http.StatusOK, page)
}
