package http

import (
	"errors"
	"net/http"
	"strconv"

	"payment-gateway/reconciliation-service/internal/domain"

	"github.com/gin-gonic/gin"
)

const (
	defaultPage = 50
	maxPage     = 100
)

// paging reads limit (1..maxPage) and offset (>= 0); false means they were invalid.
func paging(c *gin.Context) (int, int, bool) {
	limit, err1 := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultPage)))
	offset, err2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err1 != nil || err2 != nil || limit < 1 || offset < 0 {
		return 0, 0, false
	}
	return min(limit, maxPage), offset, true
}

func (h *ReconciliationHandler) HandleGetJobs(c *gin.Context) {
	limit, offset, ok := paging(c)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be 1 or more and offset 0 or more"})
		return
	}
	jobs, err := h.service.GetJobs(c.Request.Context(), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch jobs"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": jobs})
}

func (h *ReconciliationHandler) HandleGetJob(c *gin.Context) {
	job, err := h.service.GetJob(c.Request.Context(), c.Param("id"))
	if errors.Is(err, domain.ErrJobNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch the job"})
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *ReconciliationHandler) HandleGetExceptions(c *gin.Context) {
	limit, offset, ok := paging(c)
	status := c.Query("status")
	if !ok || (status != "" && status != string(domain.ExceptionStatusUnresolved) && status != string(domain.ExceptionStatusResolved)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be UNRESOLVED or RESOLVED; limit 1 or more, offset 0 or more"})
		return
	}
	exceptions, err := h.service.GetExceptions(c.Request.Context(), c.Param("id"), status, limit, offset)
	if errors.Is(err, domain.ErrJobNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch exceptions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": exceptions})
}
