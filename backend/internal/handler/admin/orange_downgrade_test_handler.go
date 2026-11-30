package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type OrangeDowngradeTestHandler struct {
	tests *service.OrangeDowngradeTestService
}

func NewOrangeDowngradeTestHandler(tests *service.OrangeDowngradeTestService) *OrangeDowngradeTestHandler {
	return &OrangeDowngradeTestHandler{tests: tests}
}

func (h *OrangeDowngradeTestHandler) GetConfig(c *gin.Context) {
	value, err := h.tests.Config(c.Request.Context())
	if err != nil {
		response.InternalError(c, "failed to load downgrade test configuration")
		return
	}
	response.Success(c, value)
}

func (h *OrangeDowngradeTestHandler) SaveConfig(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	var value service.OrangeDowngradeConfig
	if err := c.ShouldBindJSON(&value); err != nil {
		response.BadRequest(c, "invalid downgrade test configuration")
		return
	}
	updatedBy := int64(0)
	if subject, ok := middleware.GetAuthSubjectFromContext(c); ok {
		updatedBy = subject.UserID
	}
	saved, err := h.tests.SaveConfig(c.Request.Context(), value, updatedBy)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, saved)
}

// Latest returns the last run with the account that served each probe; the
// public endpoint removes those fields.
func (h *OrangeDowngradeTestHandler) Latest(c *gin.Context) {
	value, err := h.tests.Latest(c.Request.Context())
	if err != nil {
		response.InternalError(c, "failed to load downgrade test results")
		return
	}
	response.Success(c, value)
}

// RunNow starts one background probe with the saved configuration.
func (h *OrangeDowngradeTestHandler) RunNow(c *gin.Context) {
	if err := h.tests.RunNow(c.Request.Context()); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"started": true})
}

func (h *OrangeDowngradeTestHandler) PublicLatest(c *gin.Context) {
	value, err := h.tests.PublicLatest(c.Request.Context())
	if err != nil {
		response.Forbidden(c, "downgrade detection is disabled by administrator")
		return
	}
	response.Success(c, value)
}
