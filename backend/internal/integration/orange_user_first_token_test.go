package integration

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	_ "modernc.org/sqlite"
)

func newOrangeFirstTokenDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE usage_logs (
			id INTEGER PRIMARY KEY, user_id INTEGER, request_id TEXT, api_key_id INTEGER,
			created_at DATETIME, account_id INTEGER, first_token_ms INTEGER);
		CREATE TABLE orange_first_token_detail (
			usage_log_id INTEGER PRIMARY KEY, first_token_ms INTEGER, prepare_ms INTEGER,
			connection_ms INTEGER, write_ms INTEGER, headers_ms INTEGER, output_ms INTEGER,
			switches INTEGER, request_bytes BIGINT, sent_bytes BIGINT, request_encoding TEXT,
			response_encoding TEXT, protocol TEXT, reused BOOLEAN, other_in_flight INTEGER,
			attempts INTEGER, compression_us INTEGER, compression_reason TEXT, compression_verified BOOLEAN,
			pre_forward_ms INTEGER, inbound_read_ms INTEGER, includes_retry BOOLEAN);`)
	require.NoError(t, err)
	return db
}

// Orange 特有：走实际的个人查询 SQL，确认登录归属、缺失值与返回字段。
func TestOrangeUserFirstToken(t *testing.T) {
	db := newOrangeFirstTokenDB(t)
	_, err := db.Exec(`
		INSERT INTO usage_logs (id, user_id) VALUES (10, 21), (11, 22), (12, 21), (13, 21), (14, 21);
		INSERT INTO orange_first_token_detail (
			usage_log_id, first_token_ms, prepare_ms, connection_ms, write_ms, headers_ms, output_ms,
			switches, request_bytes, sent_bytes, pre_forward_ms, inbound_read_ms, includes_retry
		) VALUES
			(10, 8717, 175, 0, 184, 8356, 2, 4, 10800000, 10378860, NULL, NULL, NULL),
			(11, 900, NULL, 100, 100, 400, 200, 1, NULL, 1024, 50, NULL, true),
			(13, 3080, 40, 16, 84, 2900, 40, 3, 8192, 1024, 920, 720, true),
			(14, 3080, 40, 16, 84, 2900, 40, 0, 8192, 1024, 0, 0, false);`)
	require.NoError(t, err)
	repo := repository.NewUsageLogRepository(nil, db)
	h := handler.NewUsageHandler(service.NewUsageService(repo, nil, nil, nil), nil, nil, nil, nil)
	read := func(userID int64, id string, status int) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if userID > 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID})
		}
		c.Params = gin.Params{{Key: "id", Value: id}}
		c.Request = httptest.NewRequest(http.MethodGet, "/orange/usage/"+id+"/first-token?user_id=22", nil)
		h.OrangeUserFirstToken(c)
		require.Equal(t, status, w.Code, w.Body.String())
		return w.Body.String()
	}
	read(0, "10", http.StatusUnauthorized)
	for _, id := range []string{"0", "-1", "x"} {
		read(21, id, http.StatusBadRequest)
	}
	require.JSONEq(t, `{"detail":{"first_token_ms":8717,"prepare_ms":175,"connection_ms":0,
		"write_ms":184,"headers_ms":8356,"output_ms":2,"request_bytes":10800000}}`, gjson.Get(read(21, "10", 200), "data").Raw)
	require.JSONEq(t, `{"detail":{"first_token_ms":3080,"prepare_ms":40,"connection_ms":16,
		"write_ms":84,"headers_ms":2900,"output_ms":40,"request_bytes":8192,
		"pre_forward_ms":920,"inbound_read_ms":720,"includes_wait":true}}`, gjson.Get(read(21, "13", 200), "data").Raw)
	zero := gjson.Get(read(21, "14", 200), "data.detail")
	require.Equal(t, "0", zero.Get("pre_forward_ms").Raw)
	require.Equal(t, "0", zero.Get("inbound_read_ms").Raw)
	require.Equal(t, "false", zero.Get("includes_wait").Raw)
	for _, id := range []string{"11", "12", "99"} {
		require.JSONEq(t, `{"detail":null}`, gjson.Get(read(21, id, 200), "data").Raw)
	}
	missing := gjson.Get(read(22, "11", 200), "data.detail")
	require.Equal(t, "null", missing.Get("prepare_ms").Raw)
	require.Equal(t, "null", missing.Get("request_bytes").Raw)
	require.Equal(t, "50", missing.Get("pre_forward_ms").Raw)
	require.False(t, missing.Get("inbound_read_ms").Exists())
	require.NoError(t, db.Close())
	require.NotContains(t, read(21, "10", 500), "database is closed")
}

// Orange 特有：转发计时仍用于匹配原用量，新增的入站时间仅附加到同一条快照。
func TestOrangeFirstTokenIngressStorage(t *testing.T) {
	db := newOrangeFirstTokenDB(t)
	row := &service.UsageLog{RequestID: "req-ingress", APIKeyID: 2, AccountID: 5, CreatedAt: time.Now().UTC()}
	_, err := db.Exec(`INSERT INTO usage_logs VALUES (10, 21, ?, ?, ?, ?, 3080)`,
		row.RequestID, row.APIKeyID, row.CreatedAt, row.AccountID)
	require.NoError(t, err)
	repo := repository.NewUsageLogRepository(nil, db)
	store := repo.(interface {
		SaveOrangeFirstToken(context.Context, *service.UsageLog, *service.OrangeFirstTokenDetail) error
	})
	svc := service.NewUsageService(repo, nil, nil, nil)
	ctx := t.Context()
	pre, read, retry := 920, 720, true
	d := service.OrangeFirstTokenDetail{
		FirstTokenMS: 4000, PreForwardMS: &pre, InboundReadMS: &read, IncludesRetry: &retry,
		Protocol: "HTTP/2", RequestEncoding: "gzip", ResponseEncoding: "identity", Attempts: 2,
	}
	require.NoError(t, store.SaveOrangeFirstToken(ctx, row, &d))
	missing, err := svc.OrangeFirstToken(ctx, 10)
	require.NoError(t, err)
	require.Nil(t, missing)

	d.FirstTokenMS = 3080
	require.NoError(t, store.SaveOrangeFirstToken(ctx, row, &d))
	require.NoError(t, store.SaveOrangeFirstToken(ctx, row, &service.OrangeFirstTokenDetail{FirstTokenMS: 3080}))
	admin, err := svc.OrangeFirstToken(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, &d, admin)
	mine, err := svc.OrangeUserFirstToken(ctx, 21, 10)
	require.NoError(t, err)
	require.Equal(t, &service.OrangeUserFirstToken{
		FirstTokenMS: 3080, PreForwardMS: &pre, InboundReadMS: &read, IncludesWait: &retry,
	}, mine)
}
