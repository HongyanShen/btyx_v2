package creative

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
)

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

		paid, err := tx.CreativeEarning.Query().Where(creativeearning.WorkIDEQ(id), creativeearning.BatchIDNEQ("")).Exist(ctx)
		if err != nil {
			return false, err
		}

		if paid {
			return false, app.Conflict("这项任务已有款项入账，无法取消")
		}

		day := s.Day()
		if err := task.CheckAccountCancellation(ctx, tx, day, row.PublishingAccounts, row.PublishingHandles); err != nil {
			return false, err
		}

		if _, err := tx.CreativeEarning.Delete().Where(creativeearning.WorkIDEQ(id), creativeearning.BatchIDEQ("")).Exec(ctx); err != nil {
			return false, err
		}

		if err := tx.CreativeWork.UpdateOne(row).SetCancelDate(day).SetStatus(enum.CreativeCancelled).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, uid, enum.AuditMemberCancel, id, "分发员取消创作任务")
	})
	return err
}
