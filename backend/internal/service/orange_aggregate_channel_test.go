//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOrangeAggregateChannelFiltersAppendedModelsBeforeETag(t *testing.T) {
	head := orangePolicyTestGroup(10, PlatformOpenAI)
	tail := orangePolicyTestGroup(11, PlatformOpenAI)
	tail.AllowImageGeneration = true
	repo := splitCodexModelsAccountRepo{schedulable: map[int64][]Account{
		tail.ID: {{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://tail.example/v1",
			"model_mapping": map[string]any{"priced": "gpt-5.6", "unpriced": "gpt-5.6", "gpt-image-1": "gpt-image-1"},
		}}},
	}}
	for _, tc := range []struct {
		body, field, id string
	}{
		{`{"data":[{"id":"head"}]}`, "data", "id"},
		{`{"models":[{"slug":"head"}]}`, "models", "slug"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			headTag := codexModelsManifestBodyETag([]byte(tc.body))
			merge := func(priced, etag string) *OpenAIModelsResponse {
				channel := Channel{ID: 1, Status: StatusActive, GroupIDs: []int64{tail.ID}, RestrictModels: true,
					ModelPricing: []ChannelModelPricing{{Platform: PlatformOpenAI, Models: []string{priced}}},
				}
				svc := &OpenAIGatewayService{accountRepo: repo, channelService: newTestChannelService(
					makeStandardRepo(channel, map[int64]string{tail.ID: PlatformOpenAI}))}
				response := &OpenAIModelsResponse{Body: []byte(tc.body), ETag: headTag}
				require.NoError(t, svc.OrangeMergeAggregatedModelEntries(t.Context(), []*Group{head, tail}, head.ID, response, tc.field == "models", etag))
				return response
			}
			require.True(t, merge("other", headTag).NotModified)
			updated := merge("priced", headTag)
			require.False(t, updated.NotModified)
			require.Equal(t, []string{"head", "priced"}, orangeTestModelCatalogIDs(t, updated.Body, tc.field, tc.id))
			require.NotEqual(t, headTag, updated.ETag)
			require.True(t, merge("priced", updated.ETag).NotModified)
			require.Equal(t, headTag, merge("other", updated.ETag).ETag)
		})
	}
}
