package task

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"slices"
	"strconv"
)

type DistributionRecipient struct {
	UserID   string
	Accounts map[enum.Platform]string
}

func lockRecipients(ctx context.Context, tx *ent.Tx, members []DistributionRecipient) error {
	if len(members) == 0 {
		return nil
	}

	ids := make([]string, 0, len(members))
	for _, member := range members {
		if !slices.Contains(ids, member.UserID) {
			ids = append(ids, member.UserID)
		}
	}

	locked, err := tx.User.Query().Where(user.IDIn(ids...)).Order(ent.Asc(user.FieldID)).ForUpdate().IDs(ctx)
	if err != nil {
		return err
	}

	if len(locked) != len(ids) {
		return app.Invalid("请选择有效的分发员")
	}

	seen := make(map[string]bool)
	for _, member := range members {
		for _, binding := range member.Accounts {
			if seen[binding] {
				return app.Invalid("本次指派中同一发布账号只能选择一次")
			}

			seen[binding] = true
		}
	}

	return nil
}

func recipientRequestOwner(members []DistributionRecipient, position int) string {
	uid := members[position].UserID
	for _, prior := range members[:position] {
		if prior.UserID == uid {
			return uid + "/" + strconv.Itoa(position)
		}
	}

	return uid
}

func (s *Service) AssignDistributionMembers(ctx context.Context, actor, taskID string, members []DistributionRecipient, key string) error {
	if err := app.ValidateKey(key); err != nil {
		return err
	}

	if len(members) == 0 {
		return app.Invalid("请选择要指派的分发员")
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := lockRecipients(ctx, tx, members); err != nil {
			return false, err
		}

		item, err := tx.Task.Get(ctx, taskID)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		group := item.DistributionGroup
		if group == "" {
			group = item.ID
		}

		rows, err := tx.Task.Query().Where(task.Or(task.DistributionGroupEQ(group), task.IDEQ(group))).Order(ent.Asc(task.FieldQueuePosition), ent.Asc(task.FieldID)).ForUpdate().All(ctx)
		if err != nil {
			return false, err
		}

		replays, err := tx.Assignment.Query().Where(assignment.ActorIDEQ(actor), assignment.RequestKeyHasSuffix(":"+string(enum.SourceAssigned)+":"+key)).All(ctx)
		if err != nil {
			return false, err
		}

		if len(replays) > 0 {
			byTask := make(map[string]*ent.Assignment, len(replays))
			for _, replay := range replays {
				byTask[replay.TaskID] = replay
			}

			var ordered []*ent.Assignment
			for _, row := range rows {
				if replay := byTask[row.ID]; replay != nil {
					ordered = append(ordered, replay)
				}
			}

			if len(replays) != len(members) || len(ordered) != len(members) {
				return false, app.Conflict("这次指派已完成，请刷新后再调整名单")
			}

			for i, member := range members {
				replay := ordered[i]
				if replay.UserID != member.UserID {
					return false, app.Conflict("指派顺序已变化，请刷新")
				}

				if err := ValidatePublishingReplay(ctx, tx, member.UserID, replay.PublishingAccounts, member.Accounts); err != nil {
					return false, err
				}
			}

			return true, nil
		}

		day := s.Day()
		var available []string
		for _, row := range rows {
			if row.Online {
				available = append(available, row.CurrentVersionID)
			}
		}

		versions, err := unallocatedVersions(tx.Client(), day).Where(taskversion.IDIn(available...)).All(ctx)
		if err != nil {
			return false, err
		}

		if len(versions) < len(members) {
			return false, app.Conflict("剩余素材不足，每位分发员需分配一条素材")
		}

		free := make(map[string]bool, len(versions))
		for _, version := range versions {
			free[version.ID] = true
		}

		index := 0
		for _, row := range rows {
			if !free[row.CurrentVersionID] {
				continue
			}

			if _, err := s.allocate(ctx, tx, actor, members[index].UserID, row.ID, key, enum.SourceAssigned, members[index].Accounts, "", recipientRequestOwner(members, index)); err != nil {
				return false, err
			}

			index++
			if index == len(members) {
				break
			}
		}

		return true, nil
	})
	return err
}
