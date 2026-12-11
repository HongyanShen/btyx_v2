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

func TestDefaultWeekendAndConfiguredSingleDay(t *testing.T) {
	policy := MarketingPolicy{WithdrawalStart: 5,
		WithdrawalEnd: 7}
	thursday := time.Date(2026, 12, 10, 15, 59, 59, 0, time.UTC)
	if policy.WithdrawalOpen(thursday) || policy.WithdrawalHint(thursday) != "本周五可提现" || policy.WithdrawalDays() != "周五至周日" {
		t.Fatal("周四应提示本周五开放")
	}

	if !policy.WithdrawalOpen(thursday.Add(time.Second)) || !policy.WithdrawalOpen(thursday.Add(72*time.Hour)) || policy.WithdrawalOpen(thursday.Add(72*time.Hour+time.Second)) {
		t.Fatal("周五零点至周日结束应开放提现")
	}

	policy.WithdrawalEnd = 5
	if policy.WithdrawalLabel() != "每周五（北京时间）" || policy.WithdrawalHint(thursday.Add(48*time.Hour)) != "下周五可提现" {
		t.Fatal("单日配置应显示下次开放时间")
	}
}
