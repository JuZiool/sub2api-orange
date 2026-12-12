package service

import (
	"slices"
	"testing"
)

func TestOrangeIQOpenAIEffortsMatchMaxValidation(t *testing.T) {
	for _, tc := range []struct {
		model   string
		wantMax bool
	}{
		{"gpt-6.3-astra", true},
		{"provider/gpt-7-next", true},
		{"gpt-5.4-custom", true},
		{"openai/gpt-5.4-2026-03-05", false},
		{"gpt-5.5", false},
	} {
		t.Run(tc.model, func(t *testing.T) {
			want := []string{"low", "medium", "high"}
			if tc.wantMax {
				want = append(want, "max")
			}
			if got := orangeIQOpenAIEfforts(tc.model); !slices.Equal(got, want) {
				t.Fatalf("offered efforts = %v, want %v", got, want)
			}
			got, err := OrangeIQNormalizeEffort(PlatformOpenAI, tc.model, " MAX ")
			if tc.wantMax {
				if err != nil || got != "max" {
					t.Fatalf("expected max unchanged, got %q, err=%v", got, err)
				}
			} else if err == nil || got != "" {
				t.Fatalf("expected max rejection without fallback, got %q, err=%v", got, err)
			}
		})
	}
}
