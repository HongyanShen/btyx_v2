package creative

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
)

func creativeCancellable(row *ent.CreativeWork, policy task.MarketingPolicy, day string) bool {
	if row.BusinessDate != day {
		return false
	}

	switch row.Status {
	case enum.CreativeDraft, enum.CreativeRejected, enum.CreativePending, enum.CreativeApproved:
		return task.AllowCancellation(policy.CreativeCancel, row.Revision > 0, false, false)
	default:
		return false
	}
}

func (s *Service) Cancel(ctx context.Context, uid, id string) error {
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		row, err := tx.CreativeWork.Query().Where(creativework.IDEQ(id), creativework.UserIDEQ(uid)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.Status == enum.CreativeCancelled {
			return true, nil
		}

		policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
		}

		if !creativeCancellable(row, policy, s.Day()) {
			return false, app.Conflict("创作任务已超过可取消节点或未开放取消")
		}

		if err := ensureNoPendingAppeal(ctx, tx, row.ID); err != nil {
			return false, err
		}

		remaining, err := task.RemainingCancellations(ctx, tx.Client(), uid, row.BusinessDate, policy.CancelLimit)
		if err != nil {
			return false, err
		}

		if remaining != nil && *remaining == 0 {
			return false, app.Conflict("今天的放弃次数已用完")
		}

		if err := tx.CreativeWork.UpdateOne(row).SetStatus(enum.CreativeCancelled).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, uid, enum.AuditMemberCancel, id, "分发员取消当天创作任务")
	})
	return err
}
