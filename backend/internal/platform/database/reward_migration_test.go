package database_test

import (
	"testing"

	"baituber.cn/yanxuan/v2/ent/invitation"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/platform/database"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"github.com/shopspring/decimal"
)

func TestRewardMigrationPreservesOldCreditsAndRemovesUserWideClaimLimit(t *testing.T) {
	s := testkit.Service(t, "../../../..")
	ctx := t.Context()
	if err := s.Client.Invitation.Create().SetInviteeID("friend").SetInviterID("host").Exec(ctx); err != nil {
		t.Fatal(err)
	}

	if err := s.Client.LedgerEntry.Create().
		SetUserID("host").
		SetBusinessKey("invite:video:old").
		SetReferenceID("friend").
		SetKind(enum.LedgerInviteReward).
		SetAmountFen(decimal.NewFromInt(123)).
		Exec(ctx); err != nil {
		t.Fatal(err)
	}

	_, err := s.DB.ExecContext(ctx, `
 CREATE UNIQUE INDEX creativework_user_id_task_id ON creative_works(user_id,task_id) WHERE status <> 'cancelled';
 INSERT INTO reward_policies(id,created_at,updated_at,scope,rules) VALUES('old-policy',now(),now(),'marketing','{"videos":2,"percent":false,"fixed_fen":"125"}')
 `)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := database.Migrate(ctx, s.Config); err != nil {
			t.Fatal(err)
		}
	}

	row, err := s.Client.Invitation.Query().Where(invitation.InviteeIDEQ("friend")).Only(ctx)
	if err != nil || !row.FirstOrderCompleted {
		t.Fatalf("旧邀请奖励状态 %v %v", row, err)
	}

	rules, err := rewards.Policy(ctx, s.Client)
	if err != nil || rules.FirstOrderFen != "125" {
		t.Fatalf("旧固定金额 %q %v", rules.FirstOrderFen, err)
	}

	var removed bool
	if err := s.DB.QueryRowContext(ctx, "SELECT to_regclass('creativework_user_id_task_id') IS NULL").Scan(&removed); err != nil || !removed {
		t.Fatalf("旧索引仍存在 %v", err)
	}
}
