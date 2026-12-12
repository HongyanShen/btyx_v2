package creative

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/fileobject"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
	"context"
	"fmt"
	"github.com/shopspring/decimal"
	"slices"
	"strings"
	"time"
)

type workChange func(*ent.Tx, *ent.CreativeWork, *ent.CreativeTask) error

func (s *Service) change(ctx context.Context, id, owner string, fn workChange) error {
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := task.LockSettlementSchedule(ctx, tx); err != nil {
			return false, err
		}

		query := tx.CreativeWork.Query().Where(creativework.IDEQ(id))
		if owner != "" {
			query.Where(creativework.UserIDEQ(owner))
		}

		w, err := query.ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		t, err := tx.CreativeTask.Get(ctx, w.TaskID)
		if err != nil {
			return false, err
		}

		return true, fn(tx, w, t)
	})
	return err
}

func requireFile(ctx context.Context, tx *ent.Tx, id, uid string, video bool) error {
	row, err := tx.FileObject.Query().
		Where(fileobject.IDEQ(id), fileobject.OwnerIDEQ(uid), fileobject.StatusEQ(enum.FileReady), fileobject.IdentityPrivateEQ(false)).
		Only(ctx)
	if err != nil {
		return app.WrapMissing(err)
	}

	if (row.MediaType == enum.FileMP4) != video {
		return app.Invalid("文件类型与任务要求不符")
	}

	return nil
}

func (s *Service) Submit(ctx context.Context, uid, id string, in SubmitInput) error {
	if strings.TrimSpace(in.CopyText) == "" || len(in.Files) == 0 {
		return app.Invalid("请提交作品和发布文案")
	}

	return s.change(ctx, id, uid, func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		if w.Status == enum.CreativePending && w.Revision == in.Revision+1 && w.CopyText == in.CopyText && slices.Equal(w.Files, in.Files) {
			return nil
		}

		if w.Revision != in.Revision || w.Status != enum.CreativeDraft && w.Status != enum.CreativeRejected {
			return app.Conflict("作品状态已变化，请刷新")
		}

		if err := ensureNoPendingAppeal(ctx, tx, w.ID); err != nil {
			return err
		}

		if !s.Now().Before(t.EndsAt) {
			return app.Conflict("投稿已截止")
		}

		if err := validateCaption(t.Topics, in.CopyText); err != nil {
			return err
		}

		for _, file := range in.Files {
			if err := requireFile(ctx, tx, file, uid, t.MediaType == enum.FileMP4); err != nil {
				return err
			}
		}

		if err := tx.CreativeWork.UpdateOne(w).
			SetCopyText(in.CopyText).
			SetFiles(in.Files).
			SetStatus(enum.CreativePending).
			SetReason("").
			AddRevision(1).
			Exec(ctx); err != nil {
			return err
		}

		return app.Audit(ctx, tx, uid, enum.AuditCreativeSubmit, id, "", fmt.Sprintf("修订号：%d；附件数：%d", in.Revision, len(in.Files)))
	})
}

func (s *Service) Review(ctx context.Context, actor, id string, in ReviewInput) error {
	if !in.Approve && strings.TrimSpace(in.Reason) == "" {
		return app.Invalid("请填写驳回原因")
	}

	if in.Platform != "" {
		return s.reviewLink(ctx, actor, id, in)
	}

	return s.change(ctx, id, "", func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		status := enum.CreativeRejected
		message := "作品已驳回"
		if in.Approve {
			status = enum.CreativeApproved
			message = "作品已通过，可发布并提交链接"
		}

		if w.Revision == in.Revision && w.Status == status && w.Reason == in.Reason {
			return nil
		}

		if w.Status != enum.CreativePending || w.Revision != in.Revision {
			return app.Conflict("作品状态已变化，请刷新")
		}

		if err := tx.CreativeWork.UpdateOne(w).
			SetStatus(status).
			SetReviewerID(actor).
			SetReason(in.Reason).
			Exec(ctx); err != nil {
			return err
		}

		card := wxnotice.ReviewCard(t.Title, in.Approve, in.Reason, "subpackages/task/creative/index?work="+id)
		if err := s.Notify(ctx, tx, w.UserID, message, t.Title, id, card); err != nil {
			return err
		}

		return app.Audit(ctx, tx, actor, enum.AuditCreativeReview, id, in.Reason,
			fmt.Sprintf("修订号：%d", in.Revision), app.AuditFlag("通过", in.Approve))
	})
}

// Historical works keep the original per-platform component in their claim snapshot.
func workCreationFee(task *ent.CreativeTask, work *ent.CreativeWork) decimal.Decimal {
	amount := task.CreationFen
	if work.CreationFen != nil {
		amount = *work.CreationFen
	}

	for range task.Platforms {
		amount = amount.Add(work.PublishFen)
	}

	return amount
}

func addEarning(ctx context.Context, tx *ent.Tx, w *ent.CreativeWork, amount decimal.Decimal, likes bool, now time.Time) error {
	policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
	if err != nil {
		return err
	}

	return tx.CreativeEarning.Create().
		SetCreatedAt(now).
		SetWorkID(w.ID).
		SetUserID(w.UserID).
		SetLikesReward(likes).
		SetAmountFen(amount).
		SetEligibleAt(policy.Schedule.CreativeEligibleAt(w.CreatedAt, now)).
		Exec(ctx)
}
