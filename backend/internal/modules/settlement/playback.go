package settlement

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"strconv"
)

type PlaybackInput struct {
	Screenshot string `json:"screenshot"`
	Plays      *int   `json:"plays"`
}

func (s *Service) RecordPlayback(ctx context.Context, actor, id string, in PlaybackInput) error {
	if in.Screenshot == "" || in.Plays == nil || *in.Plays < 0 || *in.Plays > 2147483647 {
		return app.Invalid("请选择播放截图并输入有效播放量")
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		row, err := tx.Submission.Query().Where(submission.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.Screenshot != in.Screenshot {
			return false, app.Conflict("截图已更新，请重新核对")
		}

		if row.PlaybackCount != nil && *row.PlaybackCount == *in.Plays {
			return true, nil
		}

		if err := tx.Submission.UpdateOne(row).SetPlaybackCount(*in.Plays).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditPlaybackRecord, id, "按截图录入播放量", strconv.Itoa(*in.Plays))
	})
	return err
}
