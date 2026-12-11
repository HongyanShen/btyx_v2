package submission

import (
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
	"context"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/internal/domain/enum"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/trafficappeal"
	"baituber.cn/yanxuan/v2/ent/user"
	agreements "baituber.cn/yanxuan/v2/internal/modules/agreement"
	tasks "baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func (s *Service) Reissue(ctx context.Context, actorID, id string, platform enum.Platform, reason string, keepPay bool) (tasks.AssignmentDTO, error) {
	return s.ReissueWithTraffic(ctx, actorID, id, platform, reason, keepPay, false)
}

func (s *Service) ReissueWithTraffic(ctx context.Context, actorID, id string, platform enum.Platform, reason string, keepPay, limited bool) (tasks.AssignmentDTO, error) {
	return s.MarkPlatform(ctx, actorID, id, PlatformFlag{
		Platform: platform,
		Reason:   reason,
		KeepPay:  keepPay,
		Limited:  limited,
	})
}

type PlatformFlag struct {
	Platform enum.Platform
	Revision int64
	Reason   string
	KeepPay  bool
	Limited  bool
	Material *ReissueMaterial
}

type ReissueMaterial struct {
	VersionID string
	Body      string
	Files     []string
}

func (s *Service) MarkPlatform(ctx context.Context, actorID, id string, flag PlatformFlag) (tasks.AssignmentDTO, error) {
	platform := flag.Platform
	reason := flag.Reason
	keepPay := flag.KeepPay
	limited := flag.Limited
	if !platform.Valid() {
		return tasks.AssignmentDTO{}, app.Invalid("发布平台无效")
	}

	if strings.TrimSpace(reason) == "" {
		return tasks.AssignmentDTO{}, app.Invalid("请填写违规或重派原因")
	}

	requestKey := "reissue:" + id + ":" + string(platform)
	original, err := s.Client.Assignment.Get(ctx, id)
	if err != nil {
		return tasks.AssignmentDTO{}, app.WrapMissing(err)
	}

	newID, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (string, error) {
		var taskRecord *ent.Task
		var dispatchErr error
		if !keepPay {
			// Keep the same lock order as other dispatch operations.
			_, dispatchErr = tx.User.Query().
				Where(user.IDEQ(original.UserID)).
				ForUpdate().
				Only(ctx)
			if dispatchErr == nil {
				taskRecord, dispatchErr = tx.Task.Query().
					Where(task.IDEQ(original.TaskID)).
					ForUpdate().
					Only(ctx)
			}

			if dispatchErr != nil && !ent.IsNotFound(dispatchErr) {
				return "", dispatchErr
			}
		}

		assignmentRecord, err := tx.Assignment.Query().
			Where(assignment.IDEQ(id)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return "", app.WrapMissing(err)
		}

		old, err := tx.Assignment.Query().
			Where(assignment.RequestKeyEQ(requestKey)).
			Only(ctx)
		if err == nil {
			if keepPay {
				return "", app.Conflict("该平台已重新派发，请刷新后重试")
			}

			return old.ID, nil
		}

		if !ent.IsNotFound(err) {
			return "", err
		}

		if dispatchErr != nil {
			return "", app.WrapMissing(dispatchErr)
		}

		platformSubmission, err := tx.Submission.Query().
			Where(submission.AssignmentIDEQ(id), submission.PlatformEQ(platform)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return "", app.WrapMissing(err)
		}

		if platformSubmission.SettlementID != "" {
			return "", app.Conflict("已入账，请走关联原流水的调整流程")
		}

		if flag.Revision > 0 && flag.Revision != platformSubmission.Revision {
			return "", app.Conflict("平台提交已更新，请刷新后重试")
		}

		if platformSubmission.Status == enum.SubmissionWaived && keepPay {
			return id, nil
		}

		if platformSubmission.Status != enum.SubmissionApproved {
			return "", app.Conflict("仅已通过的平台可标记")
		}

		if platformSubmission.ExceptionAt != nil && platformSubmission.Visibility == enum.VisibilityUnavailable {
			pending, err := tx.TrafficAppeal.Query().Where(trafficappeal.SubmissionIDEQ(platformSubmission.ID), trafficappeal.StatusEQ(enum.AppealPending)).Exist(ctx)
			if err != nil {
				return "", err
			}

			if pending || keepPay {
				return "", app.Conflict("请先在结算异常中核对该平台，异常期间不能恢复结算")
			}
		}

		if keepPay {
			_, err = tx.Submission.UpdateOneID(platformSubmission.ID).
				SetStatus(enum.SubmissionWaived).
				SetTrafficLimited(limited).
				SetViolationFlagged(true).
				SetReason(reason).
				SetReviewerID(actorID).
				Save(ctx)
			if err != nil {
				return "", err
			}

			return id, app.Audit(ctx, tx, actorID, enum.AuditSubmissionWaive, platformSubmission.ID, reason,
				"平台："+string(platform), app.AuditFlag("照常结算", keepPay))
		}

		if err = agreements.CheckEligibility(ctx, tx, assignmentRecord.UserID); err != nil {
			return "", err
		}

		version, err := tx.TaskVersion.Get(ctx, taskRecord.CurrentVersionID)
		if err != nil {
			return "", err
		}

		if material := flag.Material; material != nil {
			if version.ID != material.VersionID {
				return "", app.Conflict("营销内容已更新，请重新打开弹框核对")
			}

			version, err = tasks.ReissueVersion(ctx, tx, actorID, version, material.Body, material.Files)
			if err != nil {
				return "", err
			}
		}

		policy, err := tasks.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return "", err
		}

		_, err = tx.Submission.UpdateOneID(platformSubmission.ID).
			SetStatus(enum.SubmissionInvalid).
			SetTrafficLimited(limited).
			SetViolationFlagged(true).
			SetReason(reason).
			Save(ctx)
		if err != nil {
			return "", err
		}

		allocatedAt := s.Now()
		day := app.BusinessDay(allocatedAt)
		usage, err := tasks.LoadDailyUsage(ctx, tx.Client(), assignmentRecord.UserID, day)
		if err != nil {
			return "", err
		}

		createAssignment := tx.Assignment.Create().
			SetUserID(assignmentRecord.UserID).
			SetTaskID(assignmentRecord.TaskID).
			SetVersionID(version.ID).
			SetPriceFen(policy.AllocationPrice(version.PriceFen)).
			SetPlatforms([]enum.Platform{platform}).
			SetSource(enum.SourceReissued).
			SetSourceID(id).
			SetBusinessDate(day).
			SetCreatedAt(allocatedAt).
			SetDueDate(day).
			SetExpiresAt(policy.Deadline(allocatedAt)).
			SetRequestKey(requestKey).
			SetActorID(actorID)
			// Reissue the original account, charging its quota only when a regular slot remains.
		if accountID := assignmentRecord.PublishingAccounts[platform]; accountID != "" {
			createAssignment.SetPublishingAccounts(map[enum.Platform]string{platform: accountID}).SetPublishingHandles(map[enum.Platform]string{platform: assignmentRecord.PublishingHandles[platform]})
			options, err := tasks.DistributionQuotaOptions(ctx, tx.Client(), assignmentRecord.UserID, day, policy.DailyLimit)
			if err != nil {
				return "", err
			}

			for _, option := range options {
				if option.Platform == platform && option.AccountID == accountID && option.Remaining > 0 {
					createAssignment.SetQuotaKey(requestKey)
					break
				}
			}
		} else if quotaKey, quotaErr := usage.DistributionSlot(assignmentRecord.UserID, day, policy); quotaErr == nil {
			createAssignment.SetQuotaKey(quotaKey)
		}

		newAssignment, err := createAssignment.Save(ctx)
		if err != nil {
			return "", err
		}

		if err = tasks.RefreshAssignment(ctx, tx, id); err != nil {
			return "", err
		}

		notice := reason
		if version.ID != assignmentRecord.VersionID {
			originalVersion, err := tx.TaskVersion.Get(ctx, assignmentRecord.VersionID)
			if err != nil {
				return "", err
			}

			if originalVersion.Body != version.Body || !slices.Equal(originalVersion.Files, version.Files) {
				notice += "，素材或发布要求已更新"
			}
		}

		card := wxnotice.Assignment(version.Title, "重新派发 · "+wxnotice.Platform(platform), notice, newAssignment.ID, *newAssignment.ExpiresAt)
		if err = s.Notify(ctx, tx, assignmentRecord.UserID, "任务重新派发", notice, newAssignment.ID, card); err != nil {
			return "", err
		}

		return newAssignment.ID, app.Audit(ctx, tx, actorID, enum.AuditTaskReissue, newAssignment.ID, reason,
			"平台："+string(platform), app.AuditFlag("照常结算", keepPay))
	})
	if err != nil {
		return tasks.AssignmentDTO{}, err
	}

	return s.TaskQueries.AdminAssignment(ctx, newID)
}
