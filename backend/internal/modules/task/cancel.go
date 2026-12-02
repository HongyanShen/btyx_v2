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
	"time"
)

// RemainingCancellations returns nil for unlimited and counts both task types for the same Beijing business day.
func RemainingCancellations(ctx context.Context, client *ent.Client, uid, day string, limit int) (*int, error) {
	if limit == 0 {
		return nil, nil
	}

	distribution, err := client.Assignment.Query().Where(assignment.UserIDEQ(uid), assignment.BusinessDateEQ(day), assignment.MemberCancelledEQ(true)).Count(ctx)
	if err != nil {
		return nil, err
	}

	creative, err := client.CreativeWork.Query().Where(creativework.UserIDEQ(uid), creativework.BusinessDateEQ(day), creativework.StatusEQ(enum.CreativeCancelled)).Count(ctx)
	if err != nil {
		return nil, err
	}

	remaining := max(0, limit-distribution-creative)
	return &remaining, nil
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

func (detail AssignmentDTO) mayCancel(policy MarketingPolicy, now time.Time) bool {
	if detail.Date != app.BusinessDay(now) || detail.Source == enum.SourceReissued || detail.Source == enum.SourceAssigned && !policy.CancelAssigned {
		return false
	}

	switch detail.Status {
	case enum.AssignmentInProgress, enum.AssignmentPendingReview, enum.AssignmentRejected, enum.AssignmentPendingSettlement:
	default:
		return false
	}

	if len(detail.Submissions) == 0 && detail.ExpiresAt != nil && !detail.ExpiresAt.After(now) {
		return false
	}

	for _, link := range detail.Submissions {
		if link.Settled || link.Screenshot != "" || link.Status != enum.SubmissionPending && link.Status != enum.SubmissionRejected && link.Status != enum.SubmissionApproved {
			return false
		}
	}

	return AllowCancellation(policy.DistributionCancel, false, len(detail.Submissions) > 0, false)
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

		policy, err := LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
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

		if !detail.mayCancel(policy, s.Now()) {
			return false, app.Conflict("当前任务已超过可取消节点或未开放取消")
		}

		remaining, err := RemainingCancellations(ctx, tx.Client(), uid, row.BusinessDate, policy.CancelLimit)
		if err != nil {
			return false, err
		}

		if remaining != nil && *remaining == 0 {
			return false, app.Conflict("今天的放弃次数已用完")
		}

		if err := tx.Assignment.UpdateOne(row).SetMemberCancelled(true).SetStatus(enum.AssignmentRevoked).ClearAllocationKey().ClearQuotaKey().Exec(ctx); err != nil {
			return false, err
		}

		if _, err := tx.Submission.Update().Where(submission.AssignmentIDEQ(id)).SetStatus(enum.SubmissionInvalid).SetViolationFlagged(false).SetTrafficLimited(false).SetReason("分发员取消当天任务").Save(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, uid, enum.AuditMemberCancel, id, "分发员取消当天任务")
	})
	return err
}
