package task

import (
	"baituber.cn/yanxuan/v2/ent"

	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"slices"
	"strconv"
)

type DistributionRecipient struct {
	MaterialNumber int
	UserID         string
	Accounts       map[enum.Platform]string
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
	if len(members) != 1 {
		return app.Invalid("每条素材请选择一位分发员")
	}

	member := members[0]
	_, err := s.AssignAccounts(ctx, actor, member.UserID, taskID, key, member.Accounts)
	return err
}
