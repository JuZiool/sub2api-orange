package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

const orangeIQGroupSlotWait = time.Second

// OrangeIQGroupTestService routes one test through the selected group's gateway scheduler.
type OrangeIQGroupTestService struct {
	groups      GroupRepository
	tests       *AccountTestService
	gateway     *GatewayService
	openai      *OpenAIGatewayService
	concurrency *ConcurrencyService
}

func NewOrangeIQGroupTestService(
	groups GroupRepository,
	tests *AccountTestService,
	gateway *GatewayService,
	openai *OpenAIGatewayService,
	concurrency *ConcurrencyService,
) *OrangeIQGroupTestService {
	return &OrangeIQGroupTestService{
		groups: groups, tests: tests, gateway: gateway, openai: openai, concurrency: concurrency,
	}
}

// Run schedules exactly once within the selected group and holds that account's slot through the probe.
func (s *OrangeIQGroupTestService) Run(parent context.Context, input OrangeIQTestInput) (*OrangeIQTestResult, error) {
	normalized, err := orangeIQNormalizeInput(input)
	if err != nil {
		return nil, err
	}
	if s == nil || s.groups == nil || s.tests == nil || s.concurrency == nil {
		return nil, errors.New("iq group test service unavailable")
	}
	if normalized.GroupID <= 0 {
		return nil, errors.New("group_id is required")
	}

	ctx, cancel := context.WithTimeout(parent, orangeIQTestRunTimeout)
	defer cancel()

	group, err := s.groups.GetByID(ctx, normalized.GroupID)
	if err != nil || group == nil {
		return nil, errors.New("group not found")
	}
	if group.Status != StatusActive {
		return nil, errors.New("group is not active")
	}

	account, upstreamModel, selection, err := s.selectAccount(ctx, group, normalized.Model)
	if err != nil {
		if selection != nil && selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		return nil, err
	}
	release, err := s.holdSelectedSlot(ctx, selection, account)
	if err != nil {
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		return nil, err
	}
	defer release()

	input.AccountID = account.ID
	input.GroupID = 0
	input.Model = upstreamModel
	input.slotAlreadyHeld = true
	result, err := RunOrangeIQTest(ctx, s.tests, s.concurrency, input)
	if err != nil {
		return nil, err
	}
	result.GroupID = group.ID
	result.GroupName = group.Name
	result.GroupPlatform = group.Platform
	result.AccountType = account.Type
	result.AccountPlatform = account.Platform
	result.RequestedModel = normalized.Model
	return result, nil
}

func (s *OrangeIQGroupTestService) selectAccount(ctx context.Context, group *Group, model string) (*Account, string, *AccountSelectionResult, error) {
	if group.Platform != PlatformComposite && !orangeIQTestSupportedPlatform(group.Platform) {
		return nil, "", nil, fmt.Errorf("IQ test does not support group platform %q", group.Platform)
	}
	platform, upstreamModel, routeCtx := group.Platform, model, ctx
	if platform == PlatformComposite {
		if s.gateway == nil {
			return nil, "", nil, errors.New("composite group routing is unavailable")
		}
		decision, matched, err := s.gateway.resolveCompositeRouteDecision(ctx, group, model, CompositeRouteEndpointAny)
		if err != nil {
			return nil, "", nil, err
		}
		if !matched {
			return nil, "", nil, fmt.Errorf("composite group has no route for model %q", model)
		}
		routeCtx = WithCompositeRouteDecision(ctx, decision)
		if target := strings.TrimSpace(decision.TargetPlatform); target != "" {
			platform = target
		}
		if rewritten := strings.TrimSpace(decision.UpstreamModel); rewritten != "" {
			upstreamModel = rewritten
		}
	}
	if !orangeIQTestSupportedPlatform(platform) {
		return nil, "", nil, fmt.Errorf("IQ test does not support composite target platform %q", platform)
	}

	groupID := group.ID
	var selection *AccountSelectionResult
	var err error
	if domain.UsesOpenAIGateway(platform) {
		if s.openai == nil {
			return nil, "", nil, errors.New("OpenAI group scheduler is unavailable")
		}
		selection, _, err = s.openai.SelectAccountWithSchedulerForCapability(
			routeCtx, &groupID, "", "", upstreamModel, nil,
			OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityChatCompletions,
			false, false, true, NormalizeOpenAICompatiblePlatform(platform),
		)
	} else {
		if s.gateway == nil {
			return nil, "", nil, errors.New("group scheduler is unavailable")
		}
		selection, err = s.gateway.SelectAccountWithLoadAwareness(routeCtx, &groupID, "", upstreamModel, nil, "", 0)
	}
	if err != nil {
		return nil, "", selection, fmt.Errorf("group scheduler could not select an account: %w", err)
	}
	if selection == nil || selection.Account == nil {
		return nil, "", selection, errors.New("group has no schedulable account for this model")
	}
	return selection.Account, upstreamModel, selection, nil
}

func orangeIQTestSupportedPlatform(platform string) bool {
	return platform == PlatformOpenAI || platform == PlatformAnthropic
}

func (s *OrangeIQGroupTestService) holdSelectedSlot(ctx context.Context, selection *AccountSelectionResult, account *Account) (func(), error) {
	if selection.Acquired {
		if selection.ReleaseFunc == nil {
			return func() {}, nil
		}
		return selection.ReleaseFunc, nil
	}

	maxConcurrency := account.Concurrency
	wait := orangeIQGroupSlotWait
	if selection.WaitPlan != nil {
		maxConcurrency = selection.WaitPlan.MaxConcurrency
		if selection.WaitPlan.Timeout > 0 && selection.WaitPlan.Timeout < wait {
			wait = selection.WaitPlan.Timeout
		}
	}
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	acquired, err := s.concurrency.AcquireAccountSlot(waitCtx, account.ID, maxConcurrency)
	if err != nil {
		return nil, fmt.Errorf("selected account concurrency slot is unavailable: %w", err)
	}
	if acquired == nil || !acquired.Acquired {
		return nil, errors.New("selected account is at its concurrency limit")
	}
	if acquired.ReleaseFunc == nil {
		return func() {}, nil
	}
	return acquired.ReleaseFunc, nil
}
