package task

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"strings"
)

// The recipient row is locked by both cancellation paths before checking the shared allowance.
func CheckAccountCancellation(ctx context.Context, tx *ent.Tx, day string, accounts, handles map[enum.Platform]string) error {
	policy, err := LoadMarketingPolicy(ctx, tx.Client())
	if err != nil {
		return err
	}

	if policy.AccountCancelLimit == 0 {
		return app.Conflict("今日不可取消任务")
	}

	distribution, err := tx.Assignment.Query().Where(assignment.CancelDateEQ(day)).Select(assignment.FieldPublishingAccounts, assignment.FieldPublishingHandles).All(ctx)
	if err != nil {
		return err
	}

	creative, err := tx.CreativeWork.Query().Where(creativework.CancelDateEQ(day)).Select(creativework.FieldPublishingAccounts, creativework.FieldPublishingHandles).All(ctx)
	if err != nil {
		return err
	}

	var prior []publishingUse
	for _, row := range distribution {
		prior = append(prior, publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	for _, row := range creative {
		prior = append(prior, publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		count := 0
		for _, use := range prior {
			if accounts[platform] != "" && accounts[platform] == use.ids[platform] || handles[platform] != "" && strings.EqualFold(handles[platform], use.handles[platform]) {
				count++
			}
		}

		if count >= policy.AccountCancelLimit {
			return app.Conflict("该发布账号今日取消次数已用完")
		}
	}

	return nil
}

func AllowCancellation(point enum.CancelPoint, draft, link, screenshot bool) bool {
	switch point {
	case enum.CancelBeforeDraft:
		return !draft && !link
	case enum.CancelBeforeLink:
		return !link
	case enum.CancelBeforeScreenshot:
		return !screenshot
	default:
		return false
	}
}

func (detail AssignmentDTO) mayCancel() bool {
	switch detail.Status {
	case enum.AssignmentInProgress, enum.AssignmentPendingReview, enum.AssignmentRejected, enum.AssignmentPendingSettlement:
	default:
		return false
	}

	for _, link := range detail.Submissions {
		if link.Settled {
			return false
		}
	}

	return true
}

func (s *Service) CancelAssignment(ctx context.Context, uid, id string) error {
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		row, err := tx.Assignment.Query().Where(assignment.IDEQ(id), assignment.UserIDEQ(uid)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.MemberCancelled {
			return true, nil
		}

		links, err := tx.Submission.Query().Where(submission.AssignmentIDEQ(id)).ForUpdate().All(ctx)
		if err != nil {
			return false, err
		}

		detail := AssignmentDTO{
			Date:      row.BusinessDate,
			Source:    row.Source,
			Status:    row.Status,
			ExpiresAt: row.ExpiresAt,
		}
		for _, link := range links {
			detail.Submissions = append(detail.Submissions, SubmissionDTO{
				Screenshot: link.Screenshot,
				Status:     link.Status,
				Settled:    link.SettlementID != "",
			})
		}

		if !detail.mayCancel() {
			return false, app.Conflict("任务已有入账或已结束，请刷新")
		}

		day := s.Day()
		if err := CheckAccountCancellation(ctx, tx, day, row.PublishingAccounts, row.PublishingHandles); err != nil {
			return false, err
		}

		if err := tx.Assignment.UpdateOne(row).
			SetMemberCancelled(true).
			SetCancelDate(day).
			ClearQuotaKey().
			SetStatus(enum.AssignmentRevoked).
			ClearAllocationKey().
			Exec(ctx); err != nil {
			return false, err
		}

		if _, err := tx.Submission.Update().Where(submission.AssignmentIDEQ(id)).SetStatus(enum.SubmissionInvalid).SetViolationFlagged(false).SetTrafficLimited(false).SetReason("分发员取消任务").Save(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, uid, enum.AuditMemberCancel, id, "分发员取消任务")
	})
	return err
}
