package task

import (
	"testing"
	"time"
)

func TestWithdrawalWindowUsesBeijingWeekdays(t *testing.T) {
	policy := MarketingPolicy{
		WithdrawalStart: 4,
		WithdrawalEnd:   7,
	}
	for raw, want := range map[string]bool{
		"2026-12-02T15:59:59Z": false,
		"2026-12-02T16:00:00Z": true,
		"2026-12-06T15:59:59Z": true,
		"2026-12-06T16:00:00Z": false,
	} {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatal(err)
		}

		if policy.WithdrawalOpen(at) != want {
			t.Errorf("incorrect availability at %s", raw)
		}
	}
}
