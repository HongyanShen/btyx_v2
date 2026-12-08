package task

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/transfer"
)

func TestConcurrentWithdrawalsCannotSpendFrozenFunds(t *testing.T) {
	services, first, _ := fundedWithdrawal(t)
	ctx := context.Background()
	record, err := services.Client.Withdrawal.Get(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}

	var succeeded atomic.Int32
	var wait sync.WaitGroup
	for index := 0; index < 8; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			if _, err := services.Withdraw(ctx, record.UserID, "500", fmt.Sprintf("concurrent-%d", index)); err == nil {
				succeeded.Add(1)
			}
		}(index)
	}

	wait.Wait()
	if succeeded.Load() != 1 {
		t.Fatalf("spent available funds %d times", succeeded.Load())
	}

	wallet, err := services.Wallet(ctx, record.UserID)
	if err != nil || wallet.AvailableFen != "0" || wallet.FrozenFen != "1500" {
		t.Fatalf("concurrent withdrawal balances: %+v, err=%v", wallet, err)
	}
}

func TestDuplicateFailedTransferRefundsExactlyOnce(t *testing.T) {
	services, withdrawal, _ := fundedWithdrawal(t)
	ctx := context.Background()
	for index := 0; index < 2; index++ {
		if err := services.ApplyTransferResult(ctx, withdrawal.ID, enum.WithdrawalFailed, "same-provider-id"); err != nil {
			t.Fatal(err)
		}
	}

	record, err := services.Client.Withdrawal.Get(ctx, withdrawal.ID)
	if err != nil {
		t.Fatal(err)
	}

	wallet, err := services.Wallet(ctx, record.UserID)
	if err != nil || wallet.AvailableFen != "1500" || wallet.FrozenFen != "0" || wallet.WithdrawnFen != "0" {
		t.Fatalf("duplicate refund balances: %+v, err=%v", wallet, err)
	}

	if err := services.ApplyTransferResult(ctx, withdrawal.ID, enum.WithdrawalSuccess, "same-provider-id"); err == nil {
		t.Fatal("failed terminal transfer was reversed")
	}
}

func TestInsufficientMerchantFundsEndsWithdrawal(t *testing.T) {
	services, bill, _ := fundedWithdrawal(t)
	ctx := context.Background()
	submits := 0
	runner := New(services, testGateway{
		submit: func(context.Context, transfer.Request) (transfer.Result, error) {
			submits++
			return transfer.Result{}, transfer.ErrInsufficientFunds
		},
	})
	for range 2 {
		if err := runner.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}

	record, err := services.Client.Withdrawal.Get(ctx, bill.ID)
	if err != nil || record.Status != enum.WithdrawalFailed || record.Reason != "提现失败，金额已退回，请联系客服" || record.ProviderID != "" {
		t.Fatalf("unexpected withdrawal: %+v, err=%v", record, err)
	}

	job, err := services.Client.Job.Query().Only(ctx)
	if err != nil || job.Status != enum.JobDone || submits != 1 {
		t.Fatalf("unexpected job: %+v, submits=%d, err=%v", job, submits, err)
	}

	balance, err := services.Wallet(ctx, record.UserID)
	if err != nil || balance.AvailableFen != "1500" || balance.FrozenFen != "0" || balance.WithdrawnFen != "0" {
		t.Fatalf("unexpected balances: %+v, err=%v", balance, err)
	}

	notice, err := services.Client.Notification.Query().Only(ctx)
	if err != nil || notice.Body != record.Reason {
		t.Fatalf("missing contact instructions: %+v, err=%v", notice, err)
	}
}

func TestInsufficientFundsCannotUndoConcurrentSuccess(t *testing.T) {
	services, bill, _ := fundedWithdrawal(t)
	ctx := context.Background()
	runner := New(services, testGateway{
		submit: func(ctx context.Context, request transfer.Request) (transfer.Result, error) {
			if err := services.ApplyTransferResult(ctx, request.ID, enum.WithdrawalSuccess, "confirmed-bill"); err != nil {
				t.Fatal(err)
			}

			return transfer.Result{}, transfer.ErrInsufficientFunds
		},
	})
	if err := runner.Tick(ctx); err == nil {
		t.Fatal("expected a conflict with the confirmed bill")
	}

	record, err := services.Client.Withdrawal.Get(ctx, bill.ID)
	if err != nil || record.Status != enum.WithdrawalSuccess || record.ProviderID != "confirmed-bill" {
		t.Fatalf("confirmed bill changed: %+v, err=%v", record, err)
	}

	balance, err := services.Wallet(ctx, record.UserID)
	if err != nil || balance.AvailableFen != "500" || balance.FrozenFen != "0" || balance.WithdrawnFen != "1000" {
		t.Fatalf("confirmed funds were refunded: %+v, err=%v", balance, err)
	}
}
