package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type OrangeIQGroupTestHandler struct {
	tests *service.OrangeIQGroupTestService
}

func NewOrangeIQGroupTestHandler(tests *service.OrangeIQGroupTestService) *OrangeIQGroupTestHandler {
	return &OrangeIQGroupTestHandler{tests: tests}
}

type orangeIQGroupTestRequest struct {
	GroupID          int64  `json:"group_id"`
	Model            string `json:"model"`
	ReasoningEffort  string `json:"reasoning_effort"`
	Prompt           string `json:"prompt"`
	ExpectedAnswer   string `json:"expected_answer"`
	MatchMode        string `json:"match_mode"`
	AppendAnswerOnly *bool  `json:"append_answer_only"`
}

// Run tests one selected group through its real gateway scheduler.
func (h *OrangeIQGroupTestHandler) Run(c *gin.Context) {
	if h.tests == nil {
		response.InternalError(c, "iq group test service is unavailable")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, orangeIQRequestBodyLimit)
	var req orangeIQGroupTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	appendOnly := true
	if req.AppendAnswerOnly != nil {
		appendOnly = *req.AppendAnswerOnly
	}
	result, err := h.tests.Run(c.Request.Context(), service.OrangeIQTestInput{
		GroupID: req.GroupID, Model: req.Model, ReasoningEffort: req.ReasoningEffort,
		Prompt: req.Prompt, ExpectedAnswer: req.ExpectedAnswer, MatchMode: req.MatchMode,
		AppendAnswerOnly: appendOnly,
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, result)
}
