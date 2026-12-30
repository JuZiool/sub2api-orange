//go:build unit

package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOrangeResponsesBaseScope(t *testing.T) {
	ctx := t.Context()
	cfg := &config.Config{}
	account := &Account{Platform: PlatformOpenAI}
	base := make([]byte, orangeResponsesMinBody)
	require.Equal(t, ctx, OrangeWithResponsesBase(ctx, cfg, account, true, base))
	cfg.Gateway.ResponsesBodySharing = true
	require.Equal(t, ctx, OrangeWithResponsesBase(ctx, nil, account, true, base))
	require.Equal(t, ctx, OrangeWithResponsesBase(ctx, cfg, account, false, base))
	require.Equal(t, ctx, OrangeWithResponsesBase(ctx, cfg, account, true, base[1:]))
	require.Equal(t, ctx, OrangeWithResponsesBase(ctx, cfg, &Account{Platform: PlatformGemini}, true, base))
	child := OrangeWithResponsesBase(ctx, cfg, account, true, base)
	require.Same(t, &base[0], &child.Value(orangeResponsesBaseKey{}).([]byte)[0])
	require.Nil(t, ctx.Value(orangeResponsesBaseKey{}))
}

func TestOrangeResponsesPartsOrderAndThreshold(t *testing.T) {
	a, b := strings.Repeat("a", 2048), strings.Repeat("b", 2048)
	base := []byte(`{"input":["` + a + `","` + b + `"]}`)
	identical := orangeResponsesParts(base, bytes.Clone(base))
	require.Len(t, identical, 1)
	require.Same(t, &base[0], &identical[0][0])
	// 乱序不能回头扫描原文；仅第二段匹配，不足整份报文的一半。
	require.Nil(t, orangeResponsesParts(base, []byte(`{"input":["`+b+`","`+a+`"]}`)))
	// 已有足够的相同内容时，后续长片段不匹配也要完整保留尾部。
	changed := []byte(`{"input":["` + a + `","` + b + `","` + strings.Repeat("c", 1500) + `"]}`)
	parts := orangeResponsesParts(base, changed)
	require.NotNil(t, parts)
	require.True(t, bytes.Equal(changed, bytes.Join(parts, nil)))
}

func TestOrangeResponsesUnverifiedUploadUnchanged(t *testing.T) {
	base := bytes.Repeat([]byte{'a'}, orangeResponsesMinBody)
	ctx := context.WithValue(t.Context(), orangeResponsesBaseKey{}, base)
	for _, name := range []string{"same storage", "small", "low match", "nonstream", "one shot", "wrong length", "error", "nil reader", "short", "long", "rewritten"} {
		t.Run(name, func(t *testing.T) {
			body := bytes.Clone(base)
			switch name {
			case "same storage":
				body = base
			case "small":
				body = body[1:]
			case "low match":
				body[0] = 'X'
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", bytes.NewReader(body))
			require.NoError(t, err)
			switch name {
			case "one shot":
				req.GetBody = nil
			case "wrong length":
				req.ContentLength--
			case "error":
				req.GetBody = func() (io.ReadCloser, error) { return nil, io.ErrClosedPipe }
			case "nil reader":
				req.GetBody = func() (io.ReadCloser, error) { return nil, nil }
			case "short", "long", "rewritten":
				wire := bytes.Clone(body)
				switch name {
				case "short":
					wire = wire[1:]
				case "long":
					wire = append(wire, ' ')
				case "rewritten":
					wire[len(wire)-1] = 'X'
				}
				req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(wire)), nil }
			}
			state := newOpenAIResponsesRejectedFieldRetryState(body)
			a := orangeResponsesAttempt{body: &body}
			a.share(ctx, req, name != "nonstream", state)
			require.Nil(t, a.parts)
			require.NotNil(t, state.initialBody)
			got, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.True(t, bytes.Equal(got, body))
		})
	}
}

func TestOrangeResponsesIndependentReplayAndRestore(t *testing.T) {
	span := strings.Repeat(`x\"y`, 64<<10)
	base := []byte(`{"model":"m1","input":["` + span + `","old","` + span + `"],"service_tier":"flex"}`)
	want := bytes.ReplaceAll(base, []byte(`"old"`), []byte(`"new-value"`))
	ctx := context.WithValue(t.Context(), orangeResponsesBaseKey{}, base)
	for _, same := range []bool{true, false} {
		body := bytes.Clone(want)
		lineage := body
		if !same {
			lineage = base
		}
		view := newOpenAIRequestView(body)
		decoded := map[string]any{"input": "stale"}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/responses", bytes.NewReader(body))
		require.NoError(t, err)
		state := newOpenAIResponsesRejectedFieldRetryState(body)
		a := orangeResponsesAttempt{body: &body, view: &view, decoded: &decoded, lineage: &lineage}
		old := body
		a.share(ctx, req, true, state)
		require.Len(t, a.parts, 5)
		require.Nil(t, body)
		require.Nil(t, decoded)
		require.Nil(t, view.body)
		require.Equal(t, "flex", view.ServiceTier)
		require.Equal(t, same, lineage == nil)
		require.Nil(t, state.initialBody)
		require.False(t, state.Allow(want))
		clear(old) // 如果任何差异片段仍借用了原转发体，下面的还原和重放都会失败。
		_, err = io.ReadFull(req.Body, make([]byte, 17))
		require.NoError(t, err)
		require.NoError(t, req.Body.Close())
		var wg sync.WaitGroup
		for _, size := range []int{31, 1024, 65536} {
			wg.Go(func() {
				r, err := req.GetBody()
				if err != nil {
					t.Error(err)
					return
				}
				defer func() { _ = r.Close() }()
				got := make([]byte, len(want))
				for offset := 0; offset < len(got); offset += size {
					if _, err := io.ReadFull(r, got[offset:min(offset+size, len(got))]); err != nil {
						t.Error(err)
						return
					}
				}
				if n, err := r.Read(got[:1]); n != 0 || err != io.EOF || !bytes.Equal(got, want) {
					t.Error("independent replay differs from original")
				}
			})
		}
		a.restore()
		wg.Wait()
		require.True(t, bytes.Equal(body, want) && bytes.Equal(view.body, want))
		if same {
			require.Same(t, &body[0], &lineage[0])
		} else {
			require.Same(t, &base[0], &lineage[0])
		}
	}
}
