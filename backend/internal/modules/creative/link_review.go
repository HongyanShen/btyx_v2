package creative

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
)

func (s *Service) Links(ctx context.Context, uid, id string, in LinksInput) error {
	work, err := s.Client.CreativeWork.Query().
		Where(creativework.IDEQ(id), creativework.UserIDEQ(uid)).
		Only(ctx)
	if err != nil {
		return app.WrapMissing(err)
	}

	switch work.Status {
	case enum.CreativeApproved, enum.CreativeLinksReview, enum.CreativeLinksRejected, enum.CreativeLinked, enum.CreativeRewarded:
	default:
		return app.Conflict("作品审核通过后可提交发布链接")
	}

	task, err := s.Client.CreativeTask.Get(ctx, work.TaskID)
	if err != nil {
		return err
	}

	if len(in.Links) == 0 || work.Status == enum.CreativeApproved && len(in.Links) != len(task.Platforms) {
		return app.Invalid("请交齐任务要求的发布链接")
	}

	rows, err := s.Client.CreativeLink.Query().Where(creativelink.WorkIDEQ(id)).All(ctx)
	if err != nil {
		return err
	}

	existing := make(map[enum.Platform]*ent.CreativeLink)
	for _, row := range rows {
		existing[row.Platform] = row
	}

	posts := make(map[enum.Platform]accounts.SubmissionPost)
	seen := make(map[enum.Platform]bool)
	for _, link := range in.Links {
		if seen[link.Platform] || !slices.Contains(task.Platforms, link.Platform) {
			return app.Invalid("请按任务指定的平台提交")
		}

		seen[link.Platform] = true
		if _, err := submission.WorkKey(link.Platform, link.URL); err != nil {
			return err
		}

		row := existing[link.Platform]
		if row != nil && row.ReviewStatus != enum.SubmissionRejected {
			continue
		}

		post, err := s.Accounts.SubmissionPost(ctx, uid, link.Platform, link.URL, work.PublishingAccounts[link.Platform])
		if err != nil {
			return err
		}

		posts[link.Platform] = post
	}

	return s.change(ctx, id, uid, func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		switch w.Status {
		case enum.CreativeApproved, enum.CreativeLinksReview, enum.CreativeLinksRejected, enum.CreativeLinked, enum.CreativeRewarded:
		default:
			return app.Conflict("作品审核通过后可提交发布链接")
		}

		changed := false
		for _, link := range in.Links {
			row, err := tx.CreativeLink.Query().
				Where(creativelink.WorkIDEQ(id), creativelink.PlatformEQ(link.Platform)).
				Only(ctx)
			if err != nil && !ent.IsNotFound(err) {
				return err
			}

			if row != nil && row.ReviewStatus != enum.SubmissionRejected {
				if row.URL == link.URL && row.ReviewRevision == link.Revision+1 {
					continue
				}

				return app.Conflict("该平台链接已提交，请刷新")
			}

			if row != nil && row.ReviewRevision != link.Revision || row == nil && (link.Revision != 0 || w.Status != enum.CreativeApproved) {
				return app.Conflict("链接状态已变化，请刷新")
			}

			if row == nil && !s.Now().Before(t.EndsAt) {
				return app.Conflict("投稿已截止")
			}

			post, ok := posts[link.Platform]
			if !ok {
				return app.Conflict("链接状态已变化，请刷新")
			}

			if err := s.Accounts.RequireAuthor(ctx, tx, uid, link.Platform, w.PublishingAccounts[link.Platform], post); err != nil {
				return err
			}

			if row == nil {
				err = tx.CreativeLink.Create().
					SetWorkID(id).
					SetPlatform(link.Platform).
					SetURL(link.URL).
					SetCreatedAt(s.Now()).
					SetAuthorAccountID(post.Author.ID).
					SetNillablePublishedAt(post.PublishedAt).
					SetNillableObservedLikes(post.Metrics.Likes).
					SetNillableObservedComments(post.Metrics.Comments).
					SetNillableObservedFavorites(post.Metrics.Favorites).
					SetReviewStatus(enum.SubmissionPending).Exec(ctx)
			} else {
				update := tx.CreativeLink.UpdateOne(row).
					SetURL(link.URL).
					SetAuthorAccountID(post.Author.ID).
					ClearPublishedAt().
					ClearObservedLikes().
					ClearObservedComments().
					ClearObservedFavorites().
					ClearPlaybackCount().
					ClearGuestCheckedAt().
					ClearExceptionAt().SetVisibility(enum.VisibilityUnchecked).
					SetReviewStatus(enum.SubmissionPending).
					SetReviewReason("").
					AddReviewRevision(1)
				err = update.SetNillablePublishedAt(post.PublishedAt).
					SetNillableObservedLikes(post.Metrics.Likes).
					SetNillableObservedComments(post.Metrics.Comments).
					SetNillableObservedFavorites(post.Metrics.Favorites).Exec(ctx)
			}

			if err != nil {
				return err
			}

			changed = true
		}

		if !changed {
			return nil
		}

		if err := tx.CreativeWork.UpdateOne(w).SetStatus(enum.CreativeLinksReview).Exec(ctx); err != nil {
			return err
		}

		return app.Audit(ctx, tx, uid, enum.AuditCreativeLink, id, "", fmt.Sprintf("提交平台数：%d", len(in.Links)))
	})
}

func (s *Service) reviewLink(ctx context.Context, actor, id string, in ReviewInput) error {
	return s.change(ctx, id, "", func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		row, err := tx.CreativeLink.Query().
			Where(creativelink.WorkIDEQ(id), creativelink.PlatformEQ(in.Platform)).
			Only(ctx)
		if err != nil {
			return app.WrapMissing(err)
		}

		status := enum.SubmissionApproved
		reason := ""
		message := "发布链接审核通过"
		if !in.Approve {
			status = enum.SubmissionRejected
			reason = strings.TrimSpace(in.Reason)
			message = "发布链接被驳回，请修改后重新提交。原因：" + reason
		}

		if row.ReviewRevision == in.Revision && row.ReviewStatus == status && row.ReviewReason == reason {
			return nil
		}

		if w.Status != enum.CreativeLinksReview || row.ReviewStatus != enum.SubmissionPending || row.ReviewRevision != in.Revision {
			return app.Conflict("链接审核状态已变化，请刷新")
		}

		if err := tx.CreativeLink.UpdateOne(row).
			SetReviewStatus(status).
			SetReviewReason(reason).Exec(ctx); err != nil {
			return err
		}

		links, err := tx.CreativeLink.Query().Where(creativelink.WorkIDEQ(id)).All(ctx)
		if err != nil {
			return err
		}

		next := enum.CreativeLinked
		for _, link := range links {
			if link.ReviewStatus == enum.SubmissionPending {
				next = enum.CreativeLinksReview
				break
			}

			if link.ReviewStatus == enum.SubmissionRejected {
				next = enum.CreativeLinksRejected
			}
		}

		if next == enum.CreativeLinked {
			if len(links) != len(t.Platforms) {
				return app.Conflict("发布链接尚未交齐")
			}

			if err := addEarning(ctx, tx, w, workCreationFee(t, w), false, s.Now()); err != nil {
				return err
			}
		}

		if err := tx.CreativeWork.UpdateOne(w).SetStatus(next).Exec(ctx); err != nil {
			return err
		}

		platform := platformNames([]enum.Platform{in.Platform})
		card := wxnotice.ReviewCard(t.Title+" · "+platform, in.Approve, reason, "subpackages/task/creative/index?work="+id)
		if err := s.Notify(ctx, tx, w.UserID, "创作链接审核结果", t.Title+" · "+platform+"："+message, id, card); err != nil {
			return err
		}

		return app.Audit(ctx, tx, actor, enum.AuditCreativeReview, id, reason, platform, fmt.Sprintf("链接修订号：%d", in.Revision), app.AuditFlag("通过", in.Approve))
	})
}
