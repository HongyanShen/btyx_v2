package settlement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/money"
	"github.com/shopspring/decimal"
)

func decisionHash(input SettlementInput) string {
	if input.Decisions == nil {
		return ""
	}

	data, _ := json.Marshal(input)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func reviewLines(lines []SettlementPreviewLine, decisions []LineDecision) (map[string]LineDecision, error) {
	originals := make(map[string]string, len(lines))
	for _, line := range lines {
		originals[line.SubmissionID] = line.AmountFen
	}

	reviewed := make(map[string]LineDecision, len(decisions))
	for _, decision := range decisions {
		original, ok := originals[decision.ID]
		if !ok {
			return nil, app.Conflict("明细已变化，请重新核对")
		}

		if _, ok := reviewed[decision.ID]; ok {
			return nil, app.Invalid("同一明细只能处理一次")
		}

		if decision.AmountFen == "" {
			decision.AmountFen = original
		}

		amount, err := money.ParseFen(decision.AmountFen)
		if err != nil || !amount.IsPositive() {
			return nil, app.Invalid("入账金额必须为正整数分")
		}

		decision.Reason = strings.TrimSpace(decision.Reason)
		if (decision.Reject || decision.AmountFen != original) && decision.Reason == "" {
			return nil, app.Invalid("拒绝入账或调整金额时必须填写理由")
		}

		if utf8.RuneCountInString(decision.Reason) > 500 {
			return nil, app.Invalid("理由最多500字")
		}

		reviewed[decision.ID] = decision
	}

	return reviewed, nil
}

func (s *Service) applyReview(ctx context.Context, tx *ent.Tx, actor string, preview SettlementPreview, input SettlementInput) (SettlementPreview, error) {
	if input.Decisions == nil {
		return preview, nil
	}

	decisions, err := reviewLines(preview.Lines, input.Decisions)
	if err != nil {
		return preview, err
	}

	day, err := time.ParseInLocation(time.DateOnly, input.Through, app.BeijingTime(time.Now()).Location())
	if err != nil {
		return preview, err
	}

	next := day.AddDate(0, 0, 7)
	result := SettlementPreview{Through: input.Through}
	total := decimal.Zero
	for _, line := range preview.Lines {
		decision, selected := decisions[line.SubmissionID]
		if !selected || decision.Reject {
			if err := holdOrReject(ctx, tx, line, next, decision.Reason, selected); err != nil {
				return result, err
			}

			action := "顺延至" + next.Format(time.DateOnly)
			if decision.Reject {
				action = "拒绝入账"
				amount := decimal.RequireFromString(line.AmountFen).Shift(-2).StringFixed(2)
				body := input.Through + " 结算的「" + line.itemLabel + "」（" + amount + " 元）未予入账。拒绝原因：" + decision.Reason + "。如有异议，请通过「我的 → 联系客服」申诉。"
				if err := s.Notify(ctx, tx, line.UserID, "结算入账未通过", body, line.SubmissionID); err != nil {
					return result, err
				}
			}

			if err := app.Audit(ctx, tx, actor, enum.AuditSettlementCredit, line.SubmissionID, decision.Reason, action); err != nil {
				return result, err
			}

			continue
		}

		if decision.AmountFen != line.AmountFen {
			if err := app.Audit(ctx, tx, actor, enum.AuditSettlementCredit, line.SubmissionID, decision.Reason, "原金额（分）"+line.AmountFen, "入账金额（分）"+decision.AmountFen); err != nil {
				return result, err
			}

			line.AmountFen = decision.AmountFen
		}

		total = total.Add(decimal.RequireFromString(line.AmountFen))
		result.Lines = append(result.Lines, line)
	}

	result.Count = int64(len(result.Lines))
	result.AmountFen = total.String()
	return result, nil
}

func holdOrReject(ctx context.Context, tx *ent.Tx, line SettlementPreviewLine, next time.Time, reason string, reject bool) error {
	if line.eligibleAt != nil {
		opened := app.BeijingTime(*line.eligibleAt)
		next = time.Date(next.Year(), next.Month(), next.Day(), opened.Hour(), opened.Minute(), opened.Second(), opened.Nanosecond(), next.Location())
	}

	switch {
	case line.Creative:
		update := tx.CreativeEarning.UpdateOneID(line.SubmissionID)
		if reject {
			update.SetSettlementRejection(reason)
		} else {
			update.SetSettlementDeferred(true).SetEligibleAt(next)
		}
		return update.Exec(ctx)
	case line.Reward:
		update := tx.RewardEarning.UpdateOneID(line.SubmissionID)
		if reject {
			update.SetSettlementRejection(reason)
		} else {
			update.SetSettlementDeferred(true).SetEligibleAt(next)
		}
		return update.Exec(ctx)
	default:
		update := tx.Submission.UpdateOneID(line.SubmissionID)
		if reject {
			update.SetSettlementRejection(reason)
		} else {
			update.SetSettlementDeferred(true).SetEligibleDate(next.Format(time.DateOnly)).SetSettlementEligibleAt(next)
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}

		if reject {
			return task.RefreshAssignment(ctx, tx, line.AssignmentID)
		}

		return nil
	}
}

// Serialize period review and manual additions, including an initially empty period.
func lockReview(ctx context.Context, tx *ent.Tx) error {
	if err := task.LockSettlementSchedule(ctx, tx); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx, "LOCK TABLE settlement_batches IN SHARE ROW EXCLUSIVE MODE")
	return err
}
