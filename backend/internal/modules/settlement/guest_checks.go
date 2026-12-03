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
			submission.SettlementIDEQ(""),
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
					submission.SettlementIDEQ(""),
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
			func(q *sql.Selector) {
				earnings := sql.Table(creativeearning.Table)
				unpaid := sql.Select(earnings.C(creativeearning.FieldWorkID)).
					From(earnings).
					Where(sql.And(
						sql.EQ(earnings.C(creativeearning.FieldBatchID), ""),
						sql.LTE(earnings.C(creativeearning.FieldEligibleAt), now),
					))
				q.Where(sql.In(q.C(creativelink.FieldWorkID), unpaid))
			},
			creativelink.Or(
				creativelink.GuestCheckedAtIsNil(),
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
		result := s.linkVisibility(ctx, link.Platform, link.URL)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
			if _, err := tx.CreativeWork.Query().Where(creativework.IDEQ(link.WorkID)).ForUpdate().Only(ctx); err != nil {
				return false, err
			}

			update := tx.CreativeLink.Update().
				Where(creativelink.IDEQ(link.ID), creativelink.UpdatedAtEQ(link.UpdatedAt)).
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

	return nil
}
