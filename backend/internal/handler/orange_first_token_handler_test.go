package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type orangeDetailRepoStub struct{ service.UsageLogRepository }

func (orangeDetailRepoStub) GetOrangeFirstToken(_ context.Context, id int64) (*service.OrangeFirstTokenDetail, error) {
	switch id {
	case 4:
		return &service.OrangeFirstTokenDetail{FirstTokenMS: 12380, RequestEncoding: "gzip"}, nil
	case 5:
		return nil, errors.New("private diagnostic")
	case 6:
		pre, read, retry := 920, 720, true
		return &service.OrangeFirstTokenDetail{
			FirstTokenMS: 3080, PreForwardMS: &pre, InboundReadMS: &read, IncludesRetry: &retry,
		}, nil
	}
	return nil, nil
}
func (orangeDetailRepoStub) SaveOrangeFirstToken(context.Context, *service.UsageLog, *service.OrangeFirstTokenDetail) error {
	return nil
}

func TestOrangeFirstTokenHandler(t *testing.T) {
	h := &UsageHandler{usageService: service.NewUsageService(orangeDetailRepoStub{}, nil, nil, nil)}
	engine := gin.New()
	engine.GET("/usage/:id/first-token", h.OrangeAdminFirstToken)
	for path, code := range map[string]int{"4": 200, "3": 200, "5": 500, "6": 200, "0": 400, "-1": 400, "x": 400} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/usage/"+path+"/first-token", nil))
		require.Equal(t, code, w.Code)
		body := w.Body.String()
		require.NotContains(t, body, "private diagnostic")
		switch path {
		case "4":
			require.Equal(t, int64(12380), gjson.Get(body, "data.detail.first_token_ms").Int())
			require.Equal(t, "null", gjson.Get(body, "data.detail.prepare_ms").Raw)
		case "3":
			require.Equal(t, "null", gjson.Get(body, "data.detail").Raw)
		case "6":
			detail := gjson.Get(body, "data.detail")
			require.Equal(t, "3080", detail.Get("first_token_ms").Raw)
			require.Equal(t, "920", detail.Get("pre_forward_ms").Raw)
			require.Equal(t, "720", detail.Get("inbound_read_ms").Raw)
			require.Equal(t, "true", detail.Get("includes_retry").Raw)
			require.False(t, detail.Get("includes_wait").Exists())
		}
	}
}
