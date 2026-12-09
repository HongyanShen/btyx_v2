package settlement

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/fileobject"
	"baituber.cn/yanxuan/v2/ent/invitation"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"context"
	"github.com/shopspring/decimal"
)

func distributionCommission(ctx context.Context, tx *ent.Tx, line SettlementPreviewLine, amount decimal.Decimal) (decimal.Decimal, error) {
	invited, err := tx.Invitation.Query().Where(invitation.InviteeIDEQ(line.UserID)).Exist(ctx)
	if err != nil || !invited {
		return decimal.Zero, err
	}

	a, err := tx.Assignment.Get(ctx, line.AssignmentID)
	if err != nil {
		return decimal.Zero, err
	}

	version, err := tx.TaskVersion.Get(ctx, a.VersionID)
	if err != nil {
		return decimal.Zero, err
	}

	video, err := tx.FileObject.Query().Where(fileobject.IDIn(version.Files...), fileobject.MediaTypeEQ(enum.FileMP4)).Exist(ctx)
	if err != nil || !video {
		return decimal.Zero, err
	}

	return rewards.Commission(ctx, tx, line.UserID, a.TaskID, line.SubmissionID, amount)
}
