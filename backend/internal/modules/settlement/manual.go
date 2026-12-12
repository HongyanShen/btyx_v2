package settlement

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/rewardearning"
	"baituber.cn/yanxuan/v2/internal/domain/enrollmentstate"
	"baituber.cn/yanxuan/v2/internal/domain/enum"

	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/money"
)

type ManualEntry struct {
	UserID    string
	Through   string
	AmountFen string
	Reason    string
	Key       string
}

func (s *Service) AddManualEntry(ctx context.Context, actor string, input ManualEntry) error {
	if err := app.ValidateKey(input.Key); err != nil {
		return err
	}

	date, err := time.ParseInLocation(time.DateOnly, input.Through, app.BeijingTime(s.Now()).Location())
	if err != nil {
		return app.Invalid("请选择有效的结算日期")
	}

	amount, err := money.ParseFen(input.AmountFen)
	if err != nil || !amount.IsPositive() {
		return app.Invalid("补发金额必须大于零")
	}

	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		return app.Invalid("请填写500字以内的补发理由")
	}

	key := "manual:" + actor + ":" + input.Key
	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := lockReview(ctx, tx); err != nil {
			return false, err
		}

		existing, err := tx.RewardEarning.Query().Where(rewardearning.BusinessKeyEQ(key)).Only(ctx)
		if err == nil {
			if existing.ReferenceID != manualSignature(input, reason) {
				return false, app.Conflict("幂等键与原补发不一致")
			}

			return true, nil
		}

		if !ent.IsNotFound(err) {
			return false, err
		}

		approved, err := enrollmentstate.CanViewTaskDetails(ctx, tx.Client(), input.UserID)
		if err != nil {
			return false, err
		}

		if !approved {
			return false, app.Invalid("请选择已通过报名的分发员")
		}

		row, err := tx.RewardEarning.Create().
			SetUserID(input.UserID).
			SetKind(enum.LedgerManualCredit).
			SetReason(reason).
			SetAmountFen(amount).
			SetEligibleAt(date).
			SetBusinessKey(key).
			SetReferenceID(manualSignature(input, reason)).
			Save(ctx)
		if err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditSettlementCredit, row.ID, reason, "新增人工补发", "待核对金额（分）"+amount.String())
	})
	return err
}

func manualSignature(input ManualEntry, reason string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{input.UserID, input.Through, input.AmountFen, reason}, "\x00"))))
}
