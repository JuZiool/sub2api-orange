package service

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOrangeCompressionEligibility(t *testing.T) {
	now := time.Unix(20000, 0)
	p := OrangeCompressionPolicy{Mode: "inherit"}
	require.Equal(t, "identity", p.Coding(now))
	require.NoError(t, p.apply("auto", now))
	require.Equal(t, "zstd", p.Coding(now))
	require.Empty(t, p.Results.Zstd.Result)
	require.Zero(t, p.Results.Zstd.TestedAt)
	require.True(t, p.Results.Gzip.Enabled)
	require.ErrorIs(t, p.apply("br", now), ErrOrangeCompressionInput)
	require.Equal(t, "auto", p.Mode)
	p.Results.Zstd.Result = "passed"
	p.Results.Gzip.Result = "passed"
	require.NoError(t, p.apply("auto", now))
	require.Equal(t, "zstd", p.Coding(now))
	p.Results.Zstd.PausedUntil = now.Add(10 * time.Minute).Unix()
	require.NoError(t, p.apply("auto", now))
	require.Equal(t, "gzip", p.Coding(now))
	require.NoError(t, p.apply("zstd", now))
	require.Equal(t, "identity", p.Coding(now), "saving a fixed codec must not clear the pause")
	now = now.Add(10 * time.Minute)
	require.Equal(t, "zstd", p.Coding(now))
	require.NoError(t, p.apply("auto", now))
	p.Results.Zstd.Rejected = true
	p.Results.Zstd.Result = "rejected"
	now = now.Add(time.Hour)
	require.Equal(t, "gzip", p.Coding(now))
	require.ErrorIs(t, p.apply("zstd", now), ErrOrangeCompressionInput)
	p.Results.Zstd.Result = "passed"
	require.NoError(t, p.apply("zstd", now))
	require.Equal(t, "zstd", p.Coding(now))
	require.NoError(t, p.apply("off", now))
	require.Equal(t, "identity", p.Coding(now))
}

func TestOrangeCompressionOptionalTest(t *testing.T) {
	now := time.Unix(20000, 0)
	p := OrangeCompressionPolicy{}
	p.Results.Gzip.Result = "passed"
	require.NoError(t, p.apply("auto", now))
	require.Equal(t, "gzip", p.Coding(now), "keep the verified codec ahead of untested Zstd")
	require.NoError(t, p.apply("zstd", now))
	require.Equal(t, "zstd", p.Coding(now))
	p.Results.Zstd.Result = "unknown"
	require.NoError(t, p.apply("zstd", now))
	p.Results.Zstd.Rejected = true
	previous := p
	require.ErrorIs(t, p.apply("zstd", now), ErrOrangeCompressionInput)
	require.Equal(t, previous, p)
	p.Results.Gzip.Result = "rejected"
	require.ErrorIs(t, p.apply("gzip", now), ErrOrangeCompressionInput)
	require.ErrorIs(t, p.apply("auto", now), ErrOrangeCompressionInput)
	require.NoError(t, p.apply("inherit", now))
	require.Equal(t, "identity", p.Coding(now))
}

func TestOrangeCompressionDetectRejection(t *testing.T) {
	for _, tc := range []struct {
		status          int
		accept, message string
		want            bool
	}{
		{400, "", `{"error":{"message":"bad request"}}`, false},
		{400, "", `{"error":{"code":"unsupported_content_encoding"}}`, true},
		{415, "", "", false},
		{415, "gzip, identity", "", true},
		{415, "gzip, zstd", "", false},
		{415, "gzip;q=1, *;q=0", "", false},
		{429, "identity", "Unsupported Content-Encoding", false},
		{500, "identity", "Unsupported Content-Encoding", false},
	} {
		resp := &http.Response{StatusCode: tc.status, Header: http.Header{}}
		resp.Header.Set("Accept-Encoding", tc.accept)
		require.Equal(t, tc.want, OrangeEncodingRejected(resp, "zstd", []byte(tc.message)))
	}
}

func TestOrangeCompressionProbeRejectsNonOutput(t *testing.T) {
	for _, data := range []string{"<html>ok</html>", "data: [DONE]\n", `data: {"type":"response.completed"}`, `data: {"type":"response.output_text.delta","delta":" "}`, `data: {"type":"response.output_text.delta","error":{},"delta":"failed"}`, `data: {"choices":[{"delta":{"content":"ok"}}]}`} {
		require.False(t, orangeHasOutput(strings.NewReader(data), "responses"))
	}
}
