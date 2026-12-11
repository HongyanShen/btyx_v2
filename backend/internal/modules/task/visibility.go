package task

import (
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/task"
	"context"

	"baituber.cn/yanxuan/v2/internal/domain/enum"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func (s *Service) SetOnline(ctx context.Context, actorID, taskID string, online bool) error {
	if !online {
		_, err := s.OfflineUnclaimed(ctx, actorID, taskID, false)
		return err
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		row, err := tx.Task.Query().
			Where(task.IDEQ(taskID)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.Online {
			return true, nil
		}

		if err := tx.Task.UpdateOne(row).SetOnline(true).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actorID, enum.AuditTaskVisibility, taskID, "", app.AuditFlag("上架", online))
	})
	return err
}

func (s *Service) OfflineUnclaimed(ctx context.Context, actor, id string, batch bool) (int, error) {
	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (int, error) {
		query := tx.Task.Query().Where(task.IDEQ(id))
		if batch {
			query = tx.Task.Query().Where(task.DistributionGroupEQ(id))
		}

		rows, err := query.Order(ent.Asc(task.FieldQueuePosition), ent.Asc(task.FieldID)).ForUpdate().All(ctx)
		if err != nil {
			return 0, err
		}

		if len(rows) == 0 {
			return 0, app.NotFound()
		}

		count := 0
		for _, row := range rows {
			if !row.Online {
				continue
			}

			version, err := tx.TaskVersion.Get(ctx, row.CurrentVersionID)
			if err != nil {
				return 0, err
			}

			if version.Deadline != "" && version.Deadline < s.Day() {
				continue
			}

			taken, err := tx.Assignment.Query().Where(assignment.AllocationKeyEQ(row.ID)).Exist(ctx)
			if err != nil {
				return 0, err
			}

			if taken {
				if !batch {
					return 0, app.Conflict("该内容已分配，请刷新")
				}

				continue
			}

			if err := tx.Task.UpdateOne(row).SetOnline(false).Exec(ctx); err != nil {
				return 0, err
			}

			if err := app.Audit(ctx, tx, actor, enum.AuditTaskVisibility, row.ID, "下架未领取内容"); err != nil {
				return 0, err
			}

			count++
		}

		return count, nil
	})
}
