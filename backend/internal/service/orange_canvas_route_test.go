package service

import (
	"context"
	"testing"
)

func TestOrangeCanvasChatModel(t *testing.T) {
	for _, id := range []string{"gemini-nano-banana-2.1", "gemini-nano-banana-3", "nai-diffusion-5-full", "nai-diffusion-5-curated", "nai-diffusion-furry-3"} {
		if !OrangeCanvasChatModel(id) {
			t.Fatal(id)
		}
	}
	for _, id := range []string{"gpt-5", "nai-diffusion-*", "gemini-nano-banana-3-other", "gpt-image-2"} {
		if OrangeCanvasChatModel(id) {
			t.Fatal(id)
		}
	}
}

func TestOrangeCanvasRouteRestrictsOnlyRequestChain(t *testing.T) {
	const model = "nai-diffusion-5-full"
	groups := make([]*Group, 5)
	for i := range groups {
		groups[i] = orangePolicyTestGroup(int64(i+1), PlatformOpenAI)
		groups[i].AllowImageGeneration = i%2 == 0
	}
	groups[0].ModelAllowlist = orangePolicyTestAllowlist("gpt-image-2")
	key := orangePolicyTestAPIKey(groups...)
	ctx := WithOrangeKeyGroupRouting(context.Background(), key)
	if !OrangeRestrictCanvasRoute(ctx, key, model) || *key.GroupID != 3 {
		t.Fatal("incorrect first eligible group")
	}
	next, ok := OrangeChainNextGroupAfterFailure(ctx, key, nil)
	if !ok || next.ID != 5 || len(key.Groups) != 5 {
		t.Fatal("failover must skip denied groups without changing the stored chain")
	}
	if OrangeRestrictCanvasRoute(context.Background(), orangePolicyTestAPIKey(groups[0]), model) || OrangeRestrictCanvasRoute(context.Background(), orangePolicyTestAPIKey(groups[1]), model) {
		t.Fatal("denied standalone or uninstalled chain")
	}
	if !OrangeRestrictCanvasRoute(context.Background(), orangePolicyTestAPIKey(groups[2]), model) {
		t.Fatal("allowed standalone group")
	}
}
