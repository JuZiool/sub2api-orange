package service

import (
	"context"
	"testing"
)

type orangeIQGroupTestRepositoryStub struct {
	GroupRepository
	group *Group
}

func (r orangeIQGroupTestRepositoryStub) GetByID(context.Context, int64) (*Group, error) {
	return r.group, nil
}

func TestOrangeIQGroupTestRejectsInactiveGroupBeforeScheduling(t *testing.T) {
	service := NewOrangeIQGroupTestService(
		orangeIQGroupTestRepositoryStub{group: &Group{ID: 7, Status: "inactive"}},
		&AccountTestService{}, &GatewayService{}, &OpenAIGatewayService{}, &ConcurrencyService{},
	)
	_, err := service.Run(context.Background(), OrangeIQTestInput{
		GroupID: 7, Model: "model", Prompt: "prompt", ExpectedAnswer: "21", MatchMode: "integer",
	})
	if err == nil || err.Error() != "group is not active" {
		t.Fatalf("expected inactive group rejection, got %v", err)
	}
}

func TestOrangeIQGroupTestRejectsUnsupportedPlatformBeforeScheduling(t *testing.T) {
	service := &OrangeIQGroupTestService{}
	_, _, _, err := service.selectAccount(context.Background(), &Group{ID: 7, Platform: PlatformGemini}, "gemini-2.5-pro")
	if err == nil {
		t.Fatal("expected unsupported group platform to be rejected before scheduler access")
	}
	if !orangeIQTestSupportedPlatform(PlatformOpenAI) || !orangeIQTestSupportedPlatform(PlatformAnthropic) {
		t.Fatal("OpenAI and Anthropic should remain supported")
	}
	if orangeIQTestSupportedPlatform(PlatformGrok) {
		t.Fatal("Grok should not be advertised as supported by the current IQ probe")
	}
}

func TestOrangeIQGroupTestRetainsSchedulerAcquiredSlot(t *testing.T) {
	service := &OrangeIQGroupTestService{}
	released := 0
	release, err := service.holdSelectedSlot(context.Background(), &AccountSelectionResult{
		Acquired:    true,
		ReleaseFunc: func() { released++ },
	}, &Account{ID: 1})
	if err != nil {
		t.Fatalf("hold selected slot: %v", err)
	}
	if released != 0 {
		t.Fatal("scheduler-acquired slot was released before the probe")
	}
	release()
	if released != 1 {
		t.Fatalf("release should happen once after the probe, got %d", released)
	}
}

func TestOrangeIQGroupTestRejectsMissingGroupRepository(t *testing.T) {
	service := NewOrangeIQGroupTestService(nil, &AccountTestService{}, &GatewayService{}, &OpenAIGatewayService{}, &ConcurrencyService{})
	_, err := service.Run(context.Background(), OrangeIQTestInput{
		GroupID: 7, Model: "model", Prompt: "prompt", ExpectedAnswer: "21", MatchMode: "integer",
	})
	if err == nil || err.Error() != "iq group test service unavailable" {
		t.Fatalf("expected missing service dependency error, got %v", err)
	}
}
