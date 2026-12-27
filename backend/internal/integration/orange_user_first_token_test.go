package integration

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	_ "modernc.org/sqlite"
)

// Orange 特有：走实际的个人查询 SQL，确认登录归属、缺失值与返回字段。
func TestOrangeUserFirstToken(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE usage_logs (id INTEGER PRIMARY KEY, user_id INTEGER);
		CREATE TABLE orange_first_token_detail (
			usage_log_id INTEGER PRIMARY KEY, first_token_ms INTEGER, prepare_ms INTEGER,
			connection_ms INTEGER, write_ms INTEGER, headers_ms INTEGER, output_ms INTEGER,
			switches INTEGER, request_bytes BIGINT, sent_bytes BIGINT);
		INSERT INTO usage_logs VALUES (10, 21), (11, 22), (12, 21);
		INSERT INTO orange_first_token_detail VALUES
			(10, 8717, 175, 0, 184, 8356, 2, 4, 10800000, 10378860),
			(11, 900, NULL, 100, 100, 400, 200, 1, NULL, 1024);`)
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
	for _, id := range []string{"11", "12", "99"} {
		require.JSONEq(t, `{"detail":null}`, gjson.Get(read(21, id, 200), "data").Raw)
	}
	missing := gjson.Get(read(22, "11", 200), "data.detail")
	require.Equal(t, "null", missing.Get("prepare_ms").Raw)
	require.Equal(t, "null", missing.Get("request_bytes").Raw)
	require.NoError(t, db.Close())
	require.NotContains(t, read(21, "10", 500), "database is closed")
}
