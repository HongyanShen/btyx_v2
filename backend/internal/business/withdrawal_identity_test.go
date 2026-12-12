package business

import (
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"context"
	"github.com/shopspring/decimal"
	"strings"
	"testing"
	"time"
)

func TestWithdrawalNeedsVerifiedIdentityBeforeFreeze(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	s.Now = func() time.Time { return time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC) }
	login, err := s.DemoLogin(ctx, "withdraw-unverified")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Client.Wallet.Update().SetAvailableFen(decimal.NewFromInt(1000)).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	_, err = s.Withdraw(ctx, login.UserID, "100", "unverified-attempt")
	if err == nil || !strings.Contains(err.Error(), "实名") {
		t.Fatalf("expected identity error, got %v", err)
	}

	w := s.Client.Wallet.Query().OnlyX(ctx)
	if !w.FrozenFen.IsZero() || s.Client.Withdrawal.Query().CountX(ctx) != 0 {
		t.Fatal("unverified request froze funds or created a withdrawal")
	}
}

func TestConfiguredWithdrawalLimit(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	s.Now = func() time.Time { return time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC) }
	login, err := s.DemoLogin(ctx, "withdraw-cap")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, login.UserID); err != nil {
		t.Fatal(err)
	}

	if err := s.Client.Wallet.Update().SetAvailableFen(decimal.RequireFromString("300000")).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	before, err := s.Wallet(ctx, login.UserID)
	if err != nil || before.MaxWithdrawalFen != "100000" {
		t.Fatalf("default wallet limit %q, %v", before.MaxWithdrawalFen, err)
	}

	if _, err := s.Withdraw(ctx, login.UserID, "100001", "above-default-cap"); err == nil {
		t.Fatal("default limit exceeded")
	}

	first, err := s.Withdraw(ctx, login.UserID, "100000", "default-boundary")
	if err != nil {
		t.Fatal(err)
	}

	limit := "12345"
	if _, err := s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{MaxWithdrawalFen: &limit}); err != nil {
		t.Fatal(err)
	}

	after, err := s.Wallet(ctx, login.UserID)
	if err != nil || after.MaxWithdrawalFen != limit {
		t.Fatalf("updated wallet limit %q, %v", after.MaxWithdrawalFen, err)
	}

	for _, invalid := range []string{"0", "9", "12.5"} {
		if _, err := s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{MaxWithdrawalFen: &invalid}); err == nil {
			t.Fatalf("accepted invalid limit %q", invalid)
		}
	}

	if _, err := s.Withdraw(ctx, login.UserID, "12346", "above-updated-cap"); err == nil {
		t.Fatal("updated limit exceeded")
	}

	replay, err := s.Withdraw(ctx, login.UserID, "100000", "default-boundary")
	if err != nil || replay.ID != first.ID {
		t.Fatalf("lost original withdrawal: %v", err)
	}

	if _, err := s.Withdraw(ctx, login.UserID, limit, "updated-boundary"); err != nil {
		t.Fatal(err)
	}

	w := s.Client.Wallet.Query().OnlyX(ctx)
	if w.FrozenFen.String() != "112345" || s.Client.Withdrawal.Query().CountX(ctx) != 2 {
		t.Fatal("unexpected freezes or withdrawals")
	}
}
