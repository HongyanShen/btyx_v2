package database

import (
	"context"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/ent/userinvitecode"
	"baituber.cn/yanxuan/v2/internal/platform/invitecode"
	"entgo.io/ent/dialect/sql"
)

func backfillInviteCodes(ctx context.Context, client *ent.Client) error {
	for {
		ids, err := client.User.Query().
			Where(func(s *sql.Selector) {
				codes := sql.Table(userinvitecode.Table)
				s.Where(sql.NotIn(s.C(user.FieldID), sql.Select(codes.C(userinvitecode.FieldID)).From(codes)))
			}).
			Order(ent.Asc(user.FieldID)).
			Limit(500).
			IDs(ctx)
		if err != nil || len(ids) == 0 {
			return err
		}

		tx, err := client.Tx(ctx)
		if err != nil {
			return err
		}

		for _, id := range ids {
			if _, err := invitecode.Ensure(ctx, tx.Client(), id); err != nil {
				_ = tx.Rollback()
				return err
			}
		}

		if err := tx.Commit(); err != nil {
			return err
		}
	}
}
