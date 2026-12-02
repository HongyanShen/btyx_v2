package submission

import (
	"context"
	"slices"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/trafficappeal"
	tasks "baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func (s *Service) Submit(ctx context.Context, userID, id string, input SubmitInput) error {
	workID, err := workKey(input.Platform, input.URL)
	if err != nil {
		return err
	}

	owned, err := s.Client.Assignment.Query().Where(assignment.IDEQ(id), assignment.UserIDEQ(userID)).Only(ctx)
	if err != nil {
		return app.WrapMissing(err)
	}

	if !slices.Contains(owned.Platforms, input.Platform) {
		return app.Invalid("此任务不要求该平台")
	}

	prior, err := s.Client.Submission.Query().Where(submission.AssignmentIDEQ(id), submission.PlatformEQ(input.Platform)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}

	var post okdata.Post
	if prior == nil || prior.URL != input.URL || prior.Status == enum.SubmissionRejected {
		post, err = s.Accounts.Reader.Post(ctx, input.Platform, input.URL)
		if err != nil {
			return err
		}
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		assignmentRecord, err := tx.Assignment.Query().
			Where(assignment.IDEQ(id)).
			ForUpdate().
			Only(ctx)
		if err != nil || assignmentRecord.UserID != userID {
			return false, app.NotFound()
		}

		if assignmentRecord.Status == enum.AssignmentRevoked || assignmentRecord.Status == enum.AssignmentExpired || assignmentRecord.Status == enum.AssignmentNotPayable && assignmentRecord.Source == enum.SourceReissued {
			return false, app.Conflict("任务已结束")
		}

		if !slices.Contains(assignmentRecord.Platforms, input.Platform) {
			return false, app.Invalid("此任务不要求该平台")
		}

		policy, err := tasks.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
		}

		now := s.Now()
		var screenshotAt time.Time
		if input.Screenshot != "" {
			screenshotAt = now
		}

		eligibleAt := policy.Schedule.EligibleAt(assignmentRecord.CreatedAt, screenshotAt)
		eligibleDate := eligibleAt.Format(time.DateOnly)
		old, err := tx.Submission.Query().
			Where(submission.AssignmentIDEQ(id), submission.PlatformEQ(input.Platform)).
			Only(ctx)
		if err == nil {
			if old.Status == enum.SubmissionRejected {
				pending, err := tx.TrafficAppeal.Query().Where(trafficappeal.SubmissionIDEQ(old.ID), trafficappeal.StatusEQ(enum.AppealPending)).Exist(ctx)
				if err != nil {
					return false, err
				}

				if pending {
					return false, app.Conflict("发布链接申诉处理中，请等待答复")
				}
			}

			if old.Status == enum.SubmissionInvalid {
				return false, app.Conflict("该平台记录已失效，请使用重新派发的任务提交")
			}

			if old.SettlementID != "" {
				return false, app.Conflict("已结算记录不可修改")
			}

			if old.Screenshot != "" && input.Screenshot == "" {
				return false, app.Conflict("已提交的截图不可清空，请保留或替换截图")
			}

			if old.Status == enum.SubmissionApproved || old.Status == enum.SubmissionWaived || (old.Status == enum.SubmissionPending && old.URL == input.URL) {
				if old.URL != input.URL {
					return false, app.Conflict("已通过的作品不能替换")
				}

				textChanged := old.Status == enum.SubmissionPending && input.ShareText != "" && input.ShareText != old.ShareText
				if textChanged {
					if err := tx.Submission.UpdateOneID(old.ID).SetShareText(input.ShareText).Exec(ctx); err != nil {
						return false, err
					}

					if err := app.Audit(ctx, tx, userID, enum.AuditSubmissionSubmit, id, string(input.Platform), "更新分享原文"); err != nil {
						return false, err
					}
				}

				if old.Screenshot == input.Screenshot {
					return true, nil
				}

				update := tx.Submission.UpdateOneID(old.ID).ClearPlaybackCount()
				if old.Status == enum.SubmissionPending {
					update.AddRevision(1)
				}

				_, err = update.SetScreenshot(input.Screenshot).
					SetEligibleDate(eligibleDate).
					SetSettlementEligibleAt(eligibleAt).
					Save(ctx)
				if err != nil {
					return false, err
				}

				return true, tasks.RefreshAssignment(ctx, tx, id)
			}

			if post.Author.ID == "" {
				return false, app.Conflict("平台提交已更新，请刷新后重试")
			}

			if selected := assignmentRecord.PublishingAccounts[input.Platform]; selected != "" && selected != post.Author.ID {
				return false, app.Invalid("作品作者与领取时选择的发布账号不符")
			}

			if err := accounts.RequireAuthor(ctx, tx, userID, input.Platform, post); err != nil {
				return false, err
			}

			shareText := input.ShareText
			if shareText == "" && old.URL == input.URL {
				shareText = old.ShareText
			}

			update := tx.Submission.UpdateOneID(old.ID).
				ClearGuestCheckedAt().
				ClearExceptionAt().
				SetVisibility(enum.VisibilityUnchecked).
				ClearPlaybackCount().
				ClearObservedLikes().
				ClearObservedComments().
				ClearObservedFavorites().
				SetAuthorAccountID(post.Author.ID).
				SetNillableObservedLikes(post.Metrics.Likes).
				SetNillableObservedComments(post.Metrics.Comments).
				SetNillableObservedFavorites(post.Metrics.Favorites).
				SetURL(input.URL).
				SetShareText(shareText).
				SetWorkKey(workID).
				SetScreenshot(input.Screenshot).
				SetStatus(enum.SubmissionPending).
				SetReason("").
				SetRevision(old.Revision + 1).
				SetEligibleDate(eligibleDate).
				SetSettlementEligibleAt(eligibleAt)
			if post.PublishedAt == nil {
				update.ClearPublishedAt()
			} else {
				update.SetPublishedAt(*post.PublishedAt)
			}

			err = update.Exec(ctx)
		} else if ent.IsNotFound(err) {
			if assignmentRecord.ExpiresAt != nil && !now.Before(*assignmentRecord.ExpiresAt) {
				hasLink, err := tx.Submission.Query().
					Where(submission.AssignmentIDEQ(id)).
					Exist(ctx)
				if err != nil {
					return false, err
				}

				if !hasLink {
					return false, app.Conflict("已超过发布链接提交时限")
				}
			}

			if assignmentRecord.ExpiresAt == nil && app.BusinessDay(now) > assignmentRecord.DueDate {
				return false, app.Conflict("已过当天发布期限，请联系运营")
			}

			if selected := assignmentRecord.PublishingAccounts[input.Platform]; selected != "" && selected != post.Author.ID {
				return false, app.Invalid("作品作者与领取时选择的发布账号不符")
			}

			if err := accounts.RequireAuthor(ctx, tx, userID, input.Platform, post); err != nil {
				return false, err
			}

			_, err = tx.Submission.Create().
				SetAuthorAccountID(post.Author.ID).
				SetNillableObservedLikes(post.Metrics.Likes).
				SetNillableObservedComments(post.Metrics.Comments).
				SetNillableObservedFavorites(post.Metrics.Favorites).
				SetNillablePublishedAt(post.PublishedAt).
				SetAssignmentID(id).
				SetPlatform(input.Platform).
				SetURL(input.URL).
				SetShareText(input.ShareText).
				SetWorkKey(workID).
				SetScreenshot(input.Screenshot).
				SetEligibleDate(eligibleDate).
				SetSettlementEligibleAt(eligibleAt).
				Save(ctx)
		}

		if err != nil {
			return false, err
		}

		if err = app.Audit(ctx, tx, userID, enum.AuditSubmissionSubmit, id, string(input.Platform),
			"平台："+string(input.Platform), app.AuditFlag("含截图", input.Screenshot != "")); err != nil {
			return false, err
		}

		return true, tasks.RefreshAssignment(ctx, tx, id)
	})
	return err
}
