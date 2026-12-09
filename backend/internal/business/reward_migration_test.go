package business

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/database"
	"github.com/shopspring/decimal"
	"testing"
)

func TestExistingLedgerAcceptsRewardKindsAfterMigration(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	_, err := s.DB.ExecContext(ctx, `ALTER TABLE ledger_entries DROP CONSTRAINT ledger_kind_enum_v2, ADD CONSTRAINT kind_enum CHECK(kind IN ('settlement_credit','withdrawal_freeze','withdrawal_success','withdrawal_refund','adjustment'))`)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := database.Migrate(ctx, s.Config); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.Client.LedgerEntry.Create().SetUserID("fixture").SetBusinessKey("reward-migration").SetKind(enum.LedgerInviteReward).SetAmountFen(decimal.NewFromInt(100)).SetReferenceID("fixture").Exec(ctx); err != nil {
		t.Fatal(err)
	}
}
