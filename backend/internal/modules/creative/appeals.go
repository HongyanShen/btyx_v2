package creative

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/trafficappeal"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"strings"
)

type AppealInput struct {
	submission.AppealInput
	Revision int `json:"revision"`
}

func (s *Service) SubmitAppeal(ctx context.Context, uid, id string, in AppealInput) error {
	return s.change(ctx, id, uid, func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		if w.Status != enum.CreativeRejected || w.Revision != in.Revision {
			return app.Conflict("仅当前被驳回的作品可以申诉")
		}

		return submission.SaveAppeal(ctx, tx, uid, "", id, w.Revision, in.AppealInput, s.Now())
	})
}

func (s *Service) Appeals(ctx context.Context, uid, id string) ([]submission.Appeal, error) {
	q := s.Client.TrafficAppeal.Query().Where(trafficappeal.CreativeWorkIDNEQ(""))
	if uid != "" {
		q.Where(trafficappeal.UserIDEQ(uid), trafficappeal.CreativeWorkIDEQ(id))
	} else {
		q.Where(trafficappeal.StatusEQ(enum.AppealPending))
	}

	return submission.AppealRows(ctx, s.Client, q, uid != "", s.Now())
}

func ensureNoPendingAppeal(ctx context.Context, tx *ent.Tx, id string) error {
	pending, err := tx.TrafficAppeal.Query().Where(trafficappeal.CreativeWorkIDEQ(id), trafficappeal.StatusEQ(enum.AppealPending)).Exist(ctx)
	if err != nil {
		return err
	}

	if pending {
		return app.Conflict("作品申诉处理中，请等待答复")
	}

	return nil
}

func (s *Service) DecideAppeal(ctx context.Context, actor, id string, in submission.AppealDecision) error {
	appeal, err := s.Client.TrafficAppeal.Query().Where(trafficappeal.IDEQ(id), trafficappeal.CreativeWorkIDNEQ("")).Only(ctx)
	if err != nil {
		return app.WrapMissing(err)
	}

	in.Reason = strings.TrimSpace(in.Reason)
	if !in.Approve && in.Reason == "" {
		return app.Invalid("请填写驳回原因")
	}

	return s.change(ctx, appeal.CreativeWorkID, "", func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		row, err := tx.TrafficAppeal.Query().Where(trafficappeal.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}

		status := enum.AppealRejected
		if in.Approve {
			status = enum.AppealApproved
		}

		if row.Status == status && row.Reason == in.Reason {
			return nil
		}

		if w.Status != enum.CreativeRejected || w.Revision != row.Revision || row.Status != enum.AppealPending {
			return app.Conflict("作品或申诉状态已变化，请刷新")
		}

		if in.Approve {
			if err := tx.CreativeWork.UpdateOne(w).SetStatus(enum.CreativeApproved).SetReviewerID(actor).SetReason("").Exec(ctx); err != nil {
				return err
			}
		}

		if err := tx.TrafficAppeal.UpdateOne(row).SetReviewerID(actor).SetReason(in.Reason).SetStatus(status).Exec(ctx); err != nil {
			return err
		}

		return app.Audit(ctx, tx, actor, enum.AuditCreativeReview, w.ID, in.Reason, "作品申诉："+string(status))
	})
}
