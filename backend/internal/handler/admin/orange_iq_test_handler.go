package admin

import (
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const orangeIQRequestBodyLimit = 64 << 10

type orangeIQTestRequest struct {
	AccountID        int64  `json:"account_id"`
	Model            string `json:"model"`
	ReasoningEffort  string `json:"reasoning_effort"`
	Prompt           string `json:"prompt"`
	ExpectedAnswer   string `json:"expected_answer"`
	MatchMode        string `json:"match_mode"`
	AppendAnswerOnly *bool  `json:"append_answer_only"`
}

// OrangeIQTestCapabilities reports the safe text-test surface for one account.
func (h *AccountHandler) OrangeIQTestCapabilities(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || accountID <= 0 {
		response.BadRequest(c, "invalid account id")
		return
	}
	if h.accountTestService == nil {
		response.InternalError(c, "account test service is unavailable")
		return
	}
	caps, err := service.GetOrangeIQTestCapabilities(c.Request.Context(), h.accountTestService, accountID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "account not found")
		return
	}
	response.Success(c, caps)
}

// OrangeIQTest tests exactly the requested account; this endpoint never schedules or substitutes accounts.
func (h *AccountHandler) OrangeIQTest(c *gin.Context) {
	if h.accountTestService == nil || h.concurrencyService == nil {
		response.InternalError(c, "account test service is unavailable")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, orangeIQRequestBodyLimit)
	var req orangeIQTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	appendOnly := true
	if req.AppendAnswerOnly != nil {
		appendOnly = *req.AppendAnswerOnly
	}
	result, err := service.RunOrangeIQTest(c.Request.Context(), h.accountTestService, h.concurrencyService, service.OrangeIQTestInput{
		AccountID: req.AccountID, Model: req.Model, ReasoningEffort: req.ReasoningEffort,
		Prompt: req.Prompt, ExpectedAnswer: req.ExpectedAnswer, MatchMode: req.MatchMode,
		AppendAnswerOnly: appendOnly,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, result)
}
