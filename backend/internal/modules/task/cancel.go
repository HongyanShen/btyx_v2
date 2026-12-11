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
	"fmt"
	"strconv"
	"strings"
)

// Calendar days here are the actual cancellation days in Beijing.
func LoadCancellations(ctx context.Context, client *ent.Client, day string) (CancellationHistory, error) {
	distribution, err := client.Assignment.Query().Where(assignment.CancelDateEQ(day)).Select(assignment.FieldPublishingAccounts, assignment.FieldPublishingHandles).All(ctx)
	if err != nil {
		return nil, err
	}

	creative, err := client.CreativeWork.Query().Where(creativework.CancelDateEQ(day)).Select(creativework.FieldPublishingAccounts, creativework.FieldPublishingHandles).All(ctx)
	if err != nil {
		return nil, err
	}

	var history CancellationHistory
	for _, row := range distribution {
		history = append(history, publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	for _, row := range creative {
		history = append(history, publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	return history, nil
}

type CancellationHistory []publishingUse

func (use publishingUse) matches(platform enum.Platform, id, handle string) bool {
	return id != "" && use.ids[platform] == id || handle != "" && strings.EqualFold(use.handles[platform], handle)
}

func (history CancellationHistory) count(platform enum.Platform, id, handle string) int {
	count := 0
	for _, use := range history {
		if use.matches(platform, id, handle) {
			count++
		}
	}

	return count
}

func (history CancellationHistory) Warning(limit int, accounts, handles map[enum.Platform]string) string {
	var affected []string
	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		id, handle := accounts[platform], handles[platform]
		if id == "" && handle == "" || limit == 0 || history.count(platform, id, handle) != limit-1 {
			continue
		}

		name := "抖音"
		if platform == enum.PlatformXiaohongshu {
			name = "小红书"
		}

		if handle == "" {
			handle = id
		}

		affected = append(affected, name+" "+handle)
	}

	if len(affected) == 0 {
		return ""
	}

	return fmt.Sprintf("%s：当日取消任务达%d次，今日将不再有名额", strings.Join(affected, "、"), limit)
}

func cancelClaimReason(limit int) string {
	number := strconv.Itoa(limit)
	if limit == 2 {
		number = "两"
	}

	return "已取消" + number + "次任务，今日不可再领"
}

func CheckCancellationEnabled(ctx context.Context, tx *ent.Tx) error {
	policy, err := LoadMarketingPolicy(ctx, tx.Client())
	if err != nil {
		return err
	}

	if policy.AccountCancelLimit == 0 {
		return app.Conflict("今日不可取消任务")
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
		if err := CheckCancellationEnabled(ctx, tx); err != nil {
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
