package submission

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/fileobject"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/trafficappeal"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type AppealInput struct {
	Explanation string   `json:"explanation"`
	Files       []string `json:"files"`
}
type AppealDecision struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}
type Appeal struct {
	CanResubmit  bool              `json:"can_resubmit"`
	ID           string            `json:"id"`
	Member       string            `json:"member"`
	SubmissionID string            `json:"submission_id"`
	Files        []string          `json:"files"`
	Explanation  string            `json:"explanation"`
	Status       enum.AppealStatus `json:"status"`
	Reason       string            `json:"reason"`
	At           time.Time         `json:"at"`
}

func (s *Service) Appeals(ctx context.Context, uid, submissionID string) ([]Appeal, error) {
	query := s.Client.TrafficAppeal.Query()
	if uid != "" {
		query.Where(trafficappeal.UserIDEQ(uid))
	}

	if submissionID != "" {
		query.Where(trafficappeal.SubmissionIDEQ(submissionID))
	}

	rows, err := query.Order(ent.Desc(trafficappeal.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, err
	}

	var allowRepeat bool
	if uid != "" && len(rows) > 0 {
		policy, err := task.LoadMarketingPolicy(ctx, s.Client)
		if err != nil {
			return nil, err
		}

		allowRepeat = policy.RepeatAppeal
	}

	out := make([]Appeal, 0, len(rows))
	for _, row := range rows {
		out = append(out, Appeal{
			CanResubmit:  allowRepeat && row.Status == enum.AppealRejected,
			ID:           row.ID,
			Member:       row.UserID,
			SubmissionID: row.SubmissionID,
			Files:        row.Files,
			Explanation:  row.Explanation,
			Status:       row.Status,
			Reason:       row.Reason,
			At:           row.CreatedAt,
		})
	}

	return out, nil
}

func (s *Service) SubmitAppeal(ctx context.Context, uid, id string, input AppealInput) error {
	input.Explanation = strings.TrimSpace(input.Explanation)
	if input.Explanation == "" || utf8.RuneCountInString(input.Explanation) > 2000 || len(input.Files) == 0 || len(input.Files) > 9 {
		return app.Invalid("请填写 1–2000 字说明并上传 1–9 个图片或视频附件")
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		record, err := tx.Submission.Query().Where(submission.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		owns, err := tx.Assignment.Query().Where(assignment.IDEQ(record.AssignmentID), assignment.UserIDEQ(uid)).Exist(ctx)
		if err != nil {
			return false, err
		}

		if !owns {
			return false, app.NotFound()
		}

		if !record.TrafficLimited || record.Status != enum.SubmissionInvalid || record.SettlementID != "" {
			return false, app.Conflict("该记录当前不接受限流申诉")
		}

		policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
		}

		last, err := tx.TrafficAppeal.Query().Where(trafficappeal.SubmissionIDEQ(id)).Order(ent.Desc(trafficappeal.FieldCreatedAt)).First(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return false, err
		}

		if last != nil && last.Status == enum.AppealPending {
			if input.Explanation == last.Explanation && slices.Equal(input.Files, last.Files) {
				return true, nil
			}

			return false, app.Conflict("已有待审核申诉")
		}

		if last != nil && !policy.RepeatAppeal {
			return false, app.Conflict("未开放再次申诉")
		}

		count, err := tx.FileObject.Query().Where(fileobject.IDIn(input.Files...), fileobject.OwnerIDEQ(uid), fileobject.StatusEQ(enum.FileReady), fileobject.IdentityPrivateEQ(false)).Count(ctx)
		if err != nil {
			return false, err
		}

		if count != len(input.Files) {
			return false, app.Invalid("附件无效、重复或尚未上传完成")
		}

		appeal, err := tx.TrafficAppeal.Create().SetUserID(uid).SetSubmissionID(id).SetExplanation(input.Explanation).SetFiles(input.Files).Save(ctx)
		if err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, uid, enum.AuditTrafficAppeal, appeal.ID, "已提交限流申诉")
	})
	return err
}

func (s *Service) ReviewAppeal(ctx context.Context, actor, id string, in AppealDecision) error {
	in.Reason = strings.TrimSpace(in.Reason)
	if !in.Approve && in.Reason == "" {
		return app.Invalid("请填写驳回原因")
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		appeal, err := tx.TrafficAppeal.Query().Where(trafficappeal.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		status := enum.AppealRejected
		if in.Approve {
			status = enum.AppealApproved
		}

		if appeal.Status != enum.AppealPending {
			if appeal.Status == status && appeal.Reason == in.Reason {
				return true, nil
			}

			return false, app.Conflict("申诉已审核，请刷新")
		}

		record, err := tx.Submission.Get(ctx, appeal.SubmissionID)
		if err != nil {
			return false, err
		}

		if _, err := tx.Assignment.Query().Where(assignment.IDEQ(record.AssignmentID)).ForUpdate().Only(ctx); err != nil {
			return false, err
		}

		record, err = tx.Submission.Query().Where(submission.IDEQ(record.ID)).ForUpdate().Only(ctx)
		if err != nil {
			return false, err
		}

		if !record.TrafficLimited || record.Status != enum.SubmissionInvalid || record.SettlementID != "" {
			return false, app.Conflict("原记录状态已变化")
		}

		if in.Approve {
			policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
			if err != nil {
				return false, err
			}

			if !policy.PayBoth {
				if err := stopReplacementPayment(ctx, tx, record); err != nil {
					return false, err
				}
			}

			if err := tx.Submission.UpdateOne(record).SetStatus(enum.SubmissionWaived).SetVisibility(enum.VisibilityManualVerified).SetReason("限流申诉通过").SetReviewerID(actor).Exec(ctx); err != nil {
				return false, err
			}

			if err := task.RefreshAssignment(ctx, tx, record.AssignmentID); err != nil {
				return false, err
			}
		}

		if err := tx.TrafficAppeal.UpdateOne(appeal).SetReviewerID(actor).SetStatus(status).SetReason(in.Reason).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditTrafficDecision, id, in.Reason, "结果："+string(status))
	})
	return err
}

// Reissues are per platform. Lock each descendant before changing its settlement eligibility.
func stopReplacementPayment(ctx context.Context, tx *ent.Tx, record *ent.Submission) error {
	parent := record.AssignmentID
	for {
		replacement, err := tx.Assignment.Query().Where(assignment.RequestKeyEQ("reissue:" + parent + ":" + string(record.Platform))).ForUpdate().Only(ctx)
		if ent.IsNotFound(err) {
			return nil
		}

		if err != nil {
			return err
		}

		linked, err := tx.Submission.Query().Where(submission.AssignmentIDEQ(replacement.ID), submission.PlatformEQ(record.Platform)).ForUpdate().Only(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return err
		}

		if linked != nil {
			if linked.SettlementID != "" {
				return app.Conflict("重派任务已入账，当前配置只允许一份结算")
			}

			if err := tx.Submission.UpdateOne(linked).SetStatus(enum.SubmissionInvalid).SetTrafficLimited(false).SetReason("原任务申诉已通过，仅结算原任务").Exec(ctx); err != nil {
				return err
			}
		}

		if err := tx.Assignment.UpdateOne(replacement).SetStatus(enum.AssignmentNotPayable).Exec(ctx); err != nil {
			return err
		}

		parent = replacement.ID
	}
}
