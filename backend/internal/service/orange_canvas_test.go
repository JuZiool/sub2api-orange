package service

import "testing"

func TestOrangeCanvasKeyIssue(t *testing.T) {
	head := &Group{ID: 1, Status: StatusActive, Platform: PlatformOpenAI, Hydrated: true}
	fallback := &Group{ID: 2, Status: StatusActive, Platform: PlatformOpenAI, Hydrated: true, AllowImageGeneration: true}
	key := &APIKey{Group: head, Status: StatusActive}
	check := func(want string) {
		t.Helper()
		if got := OrangeCanvasKeyIssue(key); got != want {
			t.Fatalf("issue=%q, want %q", got, want)
		}
	}
	check("denied")
	key.Groups = []*APIKeyGroupEntry{{Group: head}, {Group: fallback}}
	check("")
	fallback.Platform = PlatformGemini
	check("denied")
	head.AllowImageGeneration = true
	check("")
	head.Platform = PlatformGemini
	check("platform")
	key.Quota = 1
	key.QuotaUsed = 1
	check("quota")
	key.Status = "expired"
	check("expired")
}
