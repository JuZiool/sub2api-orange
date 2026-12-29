//go:build unit

package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func orangeMappedTestAccount(passthrough, filter bool) *Account {
	return &Account{
		ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive,
		Credentials: map[string]any{
			"api_key": "test", "base_url": "https://example.invalid",
			"model_mapping": map[string]any{
				"gpt-6.3-astra": "  gpt-5.5  ",
				"gpt-image-2":   "gpt-5.5",
				"paint":         "gpt-image-2",
				"text-*":        "gpt-5.5",
			},
		},
		Extra: map[string]any{"openai_passthrough": passthrough, "openai_passthrough_model_filter": filter},
	}
}

func TestOrangeIQAccountTestModel(t *testing.T) {
	const events = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"21\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"
	for _, tc := range []struct {
		name                string
		passthrough, filter bool
		image               string
	}{
		{"ordinary", false, false, "paint"},
		{"passthrough", true, false, "gpt-image-2"},
		{"filtered", true, true, "gpt-image-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := orangeMappedTestAccount(tc.passthrough, tc.filter)
			upstream := &httpUpstreamRecorder{resp: newJSONResponse(http.StatusOK, events)}
			svc := &AccountTestService{accountRepo: &accountTestLoggingRepo{account: account}, httpUpstream: upstream, cfg: &config.Config{}}
			caps, err := GetOrangeIQTestCapabilities(context.Background(), svc, account.ID)
			require.NoError(t, err)
			offered := make(map[string][]string)
			for _, model := range caps.Models {
				offered[model.ID] = model.ReasoningEfforts
			}
			require.NotContains(t, offered, tc.image)
			require.NotContains(t, offered, "text-*")
			require.Contains(t, offered, "gpt-6.3-astra")
			if tc.passthrough && !tc.filter {
				require.Contains(t, offered, "gpt-5.5", "plain passthrough ignores stale mapping keys")
			} else {
				require.NotContains(t, offered, "gpt-5.5")
			}
			input := OrangeIQTestInput{AccountID: account.ID, Model: tc.image, Prompt: "test", ExpectedAnswer: "21", slotAlreadyHeld: true}
			_, err = RunOrangeIQTest(context.Background(), svc, &ConcurrencyService{}, input)
			require.ErrorContains(t, err, "text model")
			require.Empty(t, upstream.requests, "text-only IQ probes must not generate images")

			input.Model, input.ReasoningEffort = "gpt-6.3-astra", "max"
			result, err := RunOrangeIQTest(context.Background(), svc, &ConcurrencyService{}, input)
			if !tc.passthrough {
				require.NotContains(t, offered[input.Model], "max")
				require.ErrorContains(t, err, "gpt-5.5")
				require.Empty(t, upstream.requests)
				return
			}
			require.Contains(t, offered[input.Model], "max")
			require.NoError(t, err)
			require.Equal(t, input.Model, result.SentModel)
			require.Equal(t, input.ReasoningEffort, result.SentEffort)
			require.Equal(t, OrangeIQVerdictCorrect, result.Verdict)
			require.Len(t, upstream.requests, 1)
		})
	}
}

func TestOrangeCompressionAccountTestModel(t *testing.T) {
	for _, tc := range []struct {
		endpoint            string
		passthrough, filter bool
		want                string
	}{
		{"responses", true, false, "gpt-6.3-astra"},
		{"chat", true, true, "gpt-6.3-astra"},
		{"responses", false, false, "gpt-5.5"},
	} {
		t.Run(tc.endpoint+"/"+tc.want, func(t *testing.T) {
			upstream := &httpUpstreamRecorder{resp: newJSONResponse(http.StatusBadRequest, "{}")}
			svc := &AccountTestService{httpUpstream: upstream}
			target := orangeProbeTarget{account: orangeMappedTestAccount(tc.passthrough, tc.filter), address: "https://example.invalid/v1/" + tc.endpoint}
			_, err := svc.orangeRunProbes(context.Background(), target, OrangeCompressionInput{Endpoint: tc.endpoint, Mode: "gzip", Model: "gpt-6.3-astra"})
			require.NoError(t, err)
			require.Len(t, upstream.requests, 1)
			require.Equal(t, tc.want, gjson.GetBytes(upstream.lastBody, "model").String())
		})
	}
}
