package settlement

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"entgo.io/ent/dialect/sql"
	"time"
)

// CheckDueLinks records OKData observations outside the credit transaction.
func (s *Service) CheckDueLinks(ctx context.Context, through string) error {
	now := s.Now()
	day := app.BeijingTime(now)
	today := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	retry := now.Add(-15 * time.Minute)
	rows, err := s.Client.Submission.Query().
		Where(
			submission.SettlementRejectionEQ(""), submission.SettlementIDEQ(""),
			submission.StatusEQ(enum.SubmissionApproved),
			submission.EligibleDateNEQ(""),
			submission.EligibleDateLTE(through),
			submission.Or(submission.SettlementEligibleAtIsNil(), submission.SettlementEligibleAtLTE(now)),
			submission.Or(
				submission.GuestCheckedAtIsNil(),
				submission.And(submission.VisibilityEQ(enum.VisibilityVisible), submission.GuestCheckedAtLT(today)),
				submission.And(submission.VisibilityEQ(enum.VisibilityUnknown), submission.GuestCheckedAtLT(retry)),
			),
		).
		Order(ent.Asc(submission.FieldGuestCheckedAt), ent.Asc(submission.FieldID)).
		Limit(100).
		All(ctx)
	if err != nil {
		return err
	}

	for _, row := range rows {
		result := s.linkVisibility(ctx, row.Platform, row.URL)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
			if _, err := tx.Assignment.Query().Where(assignment.IDEQ(row.AssignmentID)).ForUpdate().Only(ctx); err != nil {
				return false, err
			}

			update := tx.Submission.Update().
				Where(
					submission.IDEQ(row.ID),
					submission.RevisionEQ(row.Revision),
					submission.StatusEQ(enum.SubmissionApproved),
					submission.SettlementRejectionEQ(""), submission.SettlementIDEQ(""),
					submission.UpdatedAtEQ(row.UpdatedAt),
				).
				SetVisibility(result).
				SetGuestCheckedAt(now)
			if result == enum.VisibilityUnavailable {
				update.SetExceptionAt(now)
			}

			return true, update.Exec(ctx)
		})
		if err != nil {
			return err
		}
	}

	links, err := s.Client.CreativeLink.Query().
		Where(
			creativelink.Or(creativelink.GuestCheckedAtIsNil(),
				creativelink.And(creativelink.VisibilityEQ(enum.VisibilityUnavailable), creativelink.ExceptionAtIsNil()), func(q *sql.Selector) {
					earnings := sql.Table(creativeearning.Table)
					unpaid := sql.Select(earnings.C(creativeearning.FieldWorkID)).
						From(earnings).
						Where(sql.And(
							sql.EQ(earnings.C(creativeearning.FieldBatchID), ""),
							sql.EQ(earnings.C(creativeearning.FieldSettlementRejection), ""),
							sql.LTE(earnings.C(creativeearning.FieldEligibleAt), now),
						))
					q.Where(sql.In(q.C(creativelink.FieldWorkID), unpaid))
				}),
			creativelink.Or(
				creativelink.GuestCheckedAtIsNil(),
				creativelink.And(creativelink.VisibilityEQ(enum.VisibilityUnavailable), creativelink.ExceptionAtIsNil()),
				creativelink.And(creativelink.VisibilityEQ(enum.VisibilityVisible), creativelink.GuestCheckedAtLT(today)),
				creativelink.And(creativelink.VisibilityEQ(enum.VisibilityUnknown), creativelink.GuestCheckedAtLT(retry)),
			),
		).
		Order(ent.Asc(creativelink.FieldGuestCheckedAt), ent.Asc(creativelink.FieldID)).
		Limit(100).
		All(ctx)
	if err != nil {
		return err
	}

	for _, link := range links {
		err := s.checkCreativeLink(ctx, link, "")
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) RecheckCreativeLink(ctx context.Context, actor, workID, linkID string) error {
	link, err := s.Client.CreativeLink.Query().Where(creativelink.IDEQ(linkID), creativelink.WorkIDEQ(workID)).Only(ctx)
	if err != nil {
		return app.WrapMissing(err)
	}

	if link.Visibility == enum.VisibilityManualVerified || link.ExceptionAt != nil {
		return app.Conflict("该链接已进入结算异常处理，请查看申诉结果")
	}

	return s.checkCreativeLink(ctx, link, actor)
}

func (s *Service) checkCreativeLink(ctx context.Context, link *ent.CreativeLink, actor string) error {
	result := s.linkVisibility(ctx, link.Platform, link.URL)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	now := s.Now()
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.CreativeWork.Query().Where(creativework.IDEQ(link.WorkID)).ForUpdate().Only(ctx); err != nil {
			return false, err
		}

		update := tx.CreativeLink.Update().Where(creativelink.IDEQ(link.ID), creativelink.UpdatedAtEQ(link.UpdatedAt)).SetVisibility(result).SetGuestCheckedAt(now)
		if result == enum.VisibilityUnavailable {
			unpaid, err := tx.CreativeEarning.Query().
				Where(creativeearning.WorkIDEQ(link.WorkID), creativeearning.BatchIDEQ(""), creativeearning.SettlementRejectionEQ("")).
				Exist(ctx)
			if err != nil {
				return false, err
			}

			if unpaid {
				update.SetExceptionAt(now)
			}
		}

		n, err := update.Save(ctx)
		if err != nil {
			return false, err
		}

		if n == 0 && actor != "" {
			return false, app.Conflict("链接状态已变化，请刷新")
		}

		if actor != "" {
			return true, app.Audit(ctx, tx, actor, enum.AuditCreativeEvidence, link.ID, "重新检测发布链接", string(result))
		}

		return true, nil
	})
	return err
}
