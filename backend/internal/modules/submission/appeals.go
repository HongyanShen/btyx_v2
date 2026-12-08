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
	SettlementException bool              `json:"settlement_exception"`
	CreativeWorkID      string            `json:"creative_work_id,omitempty"`
	Revision            int               `json:"revision"`
	ReviewDueAt         *time.Time        `json:"review_due_at,omitempty"`
	Overdue             bool              `json:"overdue"`
	CanResubmit         bool              `json:"can_resubmit"`
	ID                  string            `json:"id"`
	Member              string            `json:"member"`
	SubmissionID        string            `json:"submission_id"`
	Files               []string          `json:"files"`
	Explanation         string            `json:"explanation"`
	Status              enum.AppealStatus `json:"status"`
	Reason              string            `json:"reason"`
	At                  time.Time         `json:"at"`
}

func (s *Service) Appeals(ctx context.Context, uid, submissionID string) ([]Appeal, error) {
	query := s.Client.TrafficAppeal.Query().Where(trafficappeal.CreativeWorkIDEQ(""))
	if uid != "" {
		query.Where(trafficappeal.UserIDEQ(uid))
	}

	if submissionID != "" {
		query.Where(trafficappeal.SubmissionIDEQ(submissionID))
	}

	return AppealRows(ctx, s.Client, query, uid != "", s.Now())
}

func AppealRows(ctx context.Context, db *ent.Client, query *ent.TrafficAppealQuery, member bool, now time.Time) ([]Appeal, error) {
	rows, err := query.Order(ent.Desc(trafficappeal.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, err
	}

	var allowRepeat bool
	if member && len(rows) > 0 {
		policy, err := task.LoadMarketingPolicy(ctx, db)
		if err != nil {
			return nil, err
		}

		allowRepeat = policy.RepeatAppeal
	}

	out := make([]Appeal, 0, len(rows))
	for _, row := range rows {
		out = append(out, Appeal{
			SettlementException: row.SettlementException,
			CreativeWorkID:      row.CreativeWorkID,
			Revision:            row.Revision,
			ReviewDueAt:         row.ReviewDueAt,
			Overdue:             row.Status == enum.AppealPending && row.ReviewDueAt != nil && !now.Before(*row.ReviewDueAt),
			CanResubmit:         row.SettlementException && allowRepeat && row.Status == enum.AppealRejected,
			ID:                  row.ID,
			Member:              row.UserID,
			SubmissionID:        row.SubmissionID,
			Files:               row.Files,
			Explanation:         row.Explanation,
			Status:              row.Status,
			Reason:              row.Reason,
			At:                  row.CreatedAt,
		})
	}

	return out, nil
}

func acceptsAppeal(record *ent.Submission) bool {
	return record.SettlementID == "" && record.Status == enum.SubmissionApproved && record.Visibility == enum.VisibilityUnavailable
}

func (s *Service) SubmitAppeal(ctx context.Context, uid, id string, input AppealInput) error {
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

		if !acceptsAppeal(record) {
			return false, app.Conflict("该记录当前不接受申诉")
		}

		return true, SaveAppeal(ctx, tx, uid, id, "", int(record.Revision), input, s.Now())
	})
	return err
}

func SaveAppeal(ctx context.Context, tx *ent.Tx, uid, id, workID string, revision int, input AppealInput, now time.Time) error {
	input.Explanation = strings.TrimSpace(input.Explanation)
	if input.Explanation == "" || utf8.RuneCountInString(input.Explanation) > 2000 || len(input.Files) == 0 || len(input.Files) > 9 {
		return app.Invalid("请填写 1–2000 字说明并上传 1–9 张能看清原因的平台违规或下架通知截图")
	}

	policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
	if err != nil {
		return err
	}

	last, err := tx.TrafficAppeal.Query().Where(trafficappeal.SubmissionIDEQ(id), trafficappeal.CreativeWorkIDEQ(workID), trafficappeal.RevisionEQ(revision), trafficappeal.SettlementExceptionEQ(true)).Order(ent.Desc(trafficappeal.FieldCreatedAt)).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}

	if last != nil && last.Status == enum.AppealPending {
		if input.Explanation == last.Explanation && slices.Equal(input.Files, last.Files) {
			return nil
		}

		return app.Conflict("已有待审核申诉")
	}

	if last != nil && !policy.RepeatAppeal {
		return app.Conflict("未开放再次申诉")
	}

	count, err := tx.FileObject.Query().Where(fileobject.IDIn(input.Files...), fileobject.OwnerIDEQ(uid), fileobject.StatusEQ(enum.FileReady), fileobject.IdentityPrivateEQ(false), fileobject.MediaTypeIn(enum.FileJPEG, enum.FilePNG, enum.FileGIF, enum.FileWEBP)).Count(ctx)
	if err != nil {
		return err
	}

	if count != len(input.Files) {
		return app.Invalid("附件无效、重复或尚未上传完成")
	}

	appeal, err := tx.TrafficAppeal.Create().SetSettlementException(true).SetUserID(uid).SetSubmissionID(id).SetCreativeWorkID(workID).SetRevision(revision).SetExplanation(input.Explanation).
		SetReviewDueAt(now.AddDate(0, 0, policy.AppealDays)).SetFiles(input.Files).Save(ctx)
	if err != nil {
		return err
	}

	return app.Audit(ctx, tx, uid, enum.AuditTrafficAppeal, appeal.ID, "已提交申诉")
}

func (s *Service) ReviewAppeal(ctx context.Context, actor, id string, in AppealDecision) error {
	in.Reason = strings.TrimSpace(in.Reason)

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := task.LockSettlementSchedule(ctx, tx); err != nil {
			return false, err
		}

		appeal, err := tx.TrafficAppeal.Query().Where(trafficappeal.IDEQ(id), trafficappeal.CreativeWorkIDEQ("")).ForUpdate().Only(ctx)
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

		eligible := acceptsAppeal(record)
		if !appeal.SettlementException {
			eligible = record.SettlementID == "" && (record.Status == enum.SubmissionRejected || record.Status == enum.SubmissionInvalid && (record.TrafficLimited || record.ViolationFlagged))
		}

		if !eligible || appeal.Revision != 0 && int64(appeal.Revision) != record.Revision {
			return false, app.Conflict("原记录状态已变化")
		}

		if in.Approve {
			policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
			if err != nil {
				return false, err
			}

			if !appeal.SettlementException && !policy.PayBoth {
				if err := stopReplacementPayment(ctx, tx, record); err != nil {
					return false, err
				}
			}

			update := tx.Submission.UpdateOne(record).SetStatus(enum.SubmissionWaived).SetVisibility(enum.VisibilityManualVerified).SetReason("发布链接申诉通过").SetReviewerID(actor)
			if appeal.SettlementException {
				eligibleAt := policy.Schedule.AppealSettlementAt(s.Now())
				if record.SettlementEligibleAt == nil || eligibleAt.After(*record.SettlementEligibleAt) {
					update.SetSettlementEligibleAt(eligibleAt).SetEligibleDate(app.BusinessDay(eligibleAt))
				}
			}

			if err := update.Exec(ctx); err != nil {
				return false, err
			}

			if err := task.RefreshAssignment(ctx, tx, record.AssignmentID); err != nil {
				return false, err
			}
		}

		if err := tx.TrafficAppeal.UpdateOne(appeal).SetUpdatedAt(s.Now()).SetReviewerID(actor).SetStatus(status).SetReason(in.Reason).Exec(ctx); err != nil {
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

			if err := tx.Submission.UpdateOne(linked).SetStatus(enum.SubmissionInvalid).SetTrafficLimited(false).SetViolationFlagged(false).SetReason("原任务申诉已通过，仅结算原任务").Exec(ctx); err != nil {
				return err
			}
		}

		if err := tx.Assignment.UpdateOne(replacement).SetStatus(enum.AssignmentNotPayable).Exec(ctx); err != nil {
			return err
		}

		parent = replacement.ID
	}
}
