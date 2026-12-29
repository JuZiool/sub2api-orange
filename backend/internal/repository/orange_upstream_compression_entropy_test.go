package repository

import (
	"encoding/base64"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// 固定种子模拟已压缩附件，避免用重复字符掩盖无匹配块的压缩退化。
func orangeBase64JSON(text string, size int) []byte {
	raw := make([]byte, size)
	_, _ = rand.NewChaCha8([32]byte{42}).Read(raw)
	data := []byte(`{"text":"` + text + `","image":"data:image/png;base64,`)
	data = base64.StdEncoding.AppendEncode(data, raw)
	return append(data, '"', '}')
}

func TestOrangeCompressionZstdBase64(t *testing.T) {
	body := orangeBase64JSON("describe", 192<<10)
	req := orangeReq(t, "https://example.test/v1/responses", body)
	wire, reason, _ := orangeEncodeRequest(req, "zstd", false, false)
	defer wire.Body.Close()
	require.Equal(t, "compressed", reason)
	require.Equal(t, "zstd", wire.Header.Get("Content-Encoding"))
	encoded, err := io.ReadAll(wire.Body)
	require.NoError(t, err)
	require.Equal(t, int64(len(encoded)), wire.ContentLength)
	require.LessOrEqual(t, len(encoded), len(body)*4/5)
	decoded, err := orangeRead(encoded, "zstd")
	require.NoError(t, err)
	require.Equal(t, body, decoded)
}

func BenchmarkOrangeZstdEntropy(b *testing.B) {
	bench := func(b *testing.B, data []byte) {
		req := orangeReq(b, "https://example.test/v1/responses", data)
		b.SetBytes(req.ContentLength)
		b.ReportAllocs()
		var sent int64
		for b.Loop() {
			wire, reason, _ := orangeEncodeRequest(req, "zstd", false, false)
			if reason != "compressed" {
				b.Fatal(reason)
			}
			sent = wire.ContentLength
			_ = wire.Body.Close()
		}
		b.ReportMetric(float64(sent), "sent-B/op")
	}
	b.Run("Text", func(b *testing.B) {
		bench(b, []byte(`{"input":"`+strings.Repeat("Summarize this conversation. ", 800)+`"}`))
	})
	b.Run("Base64", func(b *testing.B) {
		bench(b, orangeBase64JSON(strings.Repeat("example repeated system prompt and message ", 14200), 36_240_000))
	})
}
