package submission

import (
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
	"context"
	"fmt"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	tasks "baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func (s *Service) ReviewAtRevision(ctx context.Context, actorID, id string, input ReviewInput) error {
	approved := input.Approved
	reason := strings.TrimSpace(input.Reason)
	if input.Revision < 1 {
		return app.Invalid("请提供待审核的提交版本")
	}

	if !input.Platform.Valid() {
		return app.Invalid("请选择一个发布平台")
	}

	if approved {
		reason = ""
	}

	if !approved && reason == "" {
		return app.Invalid("驳回必须填写原因")
	}

	status := enum.SubmissionRejected
	auditAction := enum.AuditSubmissionRejected
	if approved {
		status = enum.SubmissionApproved
		auditAction = enum.AuditSubmissionApproved
	}

	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		assignmentRecord, err := tx.Assignment.Query().
			Where(assignment.IDEQ(id)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		record, err := tx.Submission.Query().
			Where(
				submission.AssignmentIDEQ(id),
				submission.PlatformEQ(input.Platform),
			).
			Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if record.Revision != input.Revision {
			return false, app.Conflict("分发员已更新提交，请刷新后重新审核")
		}

		if record.Status == status && record.Reason == reason {
			return false, nil
		}

		if record.Status != enum.SubmissionPending {
			return false, app.Conflict("该平台记录已被处理，请刷新")
		}

		update := tx.Submission.UpdateOneID(record.ID).
			SetStatus(status).
			SetReason(reason).
			SetReviewerID(actorID)
		if approved {
			update.SetApprovedAt(s.Now()).
				SetVisibility(enum.VisibilityManualVerified)
		}

		if err := update.Exec(ctx); err != nil {
			return false, err
		}

		message := string(input.Platform) + "：" + string(status) + " " + reason
		result := "已驳回"
		remark := reason
		if approved {
			result = "已通过"
			remark = "链接已通过审核，等待结算"
		}

		card := wxnotice.TaskStatus(wxnotice.Platform(input.Platform)+"发布链接", result, remark, wxnotice.Detail(id))
		if err := s.Notify(ctx, tx, assignmentRecord.UserID, "发布审核结果", message, id, card); err != nil {
			return false, err
		}

		if err := app.Audit(ctx, tx, actorID, auditAction, record.ID, reason,
			fmt.Sprintf("平台：%s；提交修订号：%d", input.Platform, input.Revision)); err != nil {
			return false, err
		}

		return true, tasks.RefreshAssignment(ctx, tx, id)
	})
	return err
}
