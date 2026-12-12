package settlement

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/wallet"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"cmp"
	"context"
	"github.com/shopspring/decimal"
	"time"
)

func creativeRevision(row *ent.CreativeEarning) string {
	return "creative:" + row.ID + ":" + row.AmountFen.String()
}

func pendingCreative(ctx context.Context, client *ent.Client, through string, now time.Time, exact bool) ([]*ent.CreativeEarning, error) {
	day, err := time.ParseInLocation(time.DateOnly, through, app.BeijingTime(now).Location())
	if err != nil {
		return nil, err
	}

	query := client.CreativeEarning.Query().Where(creative.PayableWork).
		Where(creativeearning.SettlementRejectionEQ(""), creativeearning.BatchIDEQ(""), creativeearning.AmountFenGT(decimal.Zero), creativeearning.EligibleAtLTE(now), creativeearning.EligibleAtLT(day.AddDate(0, 0, 1)))
	if exact {
		query.Where(creativeearning.EligibleAtGTE(day))
	}

	return query.Order(ent.Asc(creativeearning.FieldID)).Limit(1001).All(ctx)
}

func lockCreative(ctx context.Context, tx *ent.Tx, lines []SettlementPreviewLine) error {
	var ids []string
	var works []string
	for _, line := range lines {
		if line.Creative {
			ids = append(ids, line.SubmissionID)
			works = append(works, line.AssignmentID)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	if _, err := tx.CreativeWork.Query().Where(creativework.IDIn(works...)).Order(ent.Asc(creativework.FieldID)).ForUpdate().All(ctx); err != nil {
		return err
	}

	_, err := tx.CreativeEarning.Query().
		Where(creativeearning.IDIn(ids...)).
		Order(ent.Asc(creativeearning.FieldID)).
		ForUpdate().
		All(ctx)
	return err
}

func creativeKind(row *ent.CreativeEarning) string {
	if row.LikesReward {
		return "创作任务 · 点赞奖励"
	}

	return "创作任务 · 基础劳务费"
}

func creditCreative(ctx context.Context, tx *ent.Tx, batch string, line SettlementPreviewLine, now time.Time) (decimal.Decimal, error) {
	row, err := tx.CreativeEarning.Get(ctx, line.SubmissionID)
	if err != nil {
		return decimal.Zero, err
	}

	day := app.BeijingTime(now)
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	blocked, err := tx.CreativeLink.Query().Where(creativelink.WorkIDEQ(row.WorkID), creativelink.Or(creativelink.VisibilityNotIn(enum.VisibilityVisible, enum.VisibilityManualVerified), creativelink.And(creativelink.VisibilityEQ(enum.VisibilityVisible), creativelink.GuestCheckedAtLT(dayStart)))).Exist(ctx)
	if err != nil {
		return decimal.Zero, err
	}

	if blocked {
		return decimal.Zero, app.Conflict("创作链接尚未通过结算前检测，请刷新")
	}

	if row.BatchID != "" || creativeRevision(row) != line.revision {
		return decimal.Zero, app.Conflict("创作奖励已经变化，请重新核对")
	}

	amount := decimal.RequireFromString(line.AmountFen)

	account, err := tx.Wallet.Query().Where(wallet.UserIDEQ(row.UserID)).Only(ctx)
	if err != nil {
		return decimal.Zero, err
	}

	if err := tx.Wallet.UpdateOne(account).
		SetAvailableFen(account.AvailableFen.Add(amount)).
		Exec(ctx); err != nil {
		return decimal.Zero, err
	}

	if err := tx.LedgerEntry.Create().
		SetUserID(row.UserID).
		SetBusinessKey("creative:" + row.ID).
		SetKind(enum.LedgerSettlementCredit).
		SetReason(creativeKind(row)).
		SetAmountFen(amount).
		SetReferenceID(row.ID).
		Exec(ctx); err != nil {
		return decimal.Zero, err
	}

	if !row.LikesReward {
		if err := rewards.FirstOrder(ctx, tx, row.UserID, now); err != nil {
			return decimal.Zero, err
		}
	}

	return amount, tx.CreativeEarning.UpdateOne(row).SetAmountFen(amount).SetBatchID(batch).Exec(ctx)
}

func (s *Service) monthCreative(ctx context.Context, start, end string, periods map[string]*WeekDTO, schedule task.MarketingSchedule, now time.Time, access MonthAccess, revisions map[string][]string, batches map[string]*ent.SettlementBatch, operators map[string]string) error {
	from, _ := time.ParseInLocation(time.DateOnly, start, now.Location())
	upto, _ := time.ParseInLocation(time.DateOnly, end, now.Location())
	ids := make([]string, 0, len(batches))
	for id := range batches {
		ids = append(ids, id)
	}

	query := s.Client.CreativeEarning.Query()
	paid := creativeearning.BatchIDIn(ids...)
	if access.Pending {
		query.Where(creativeearning.Or(paid, creativeearning.And(creativeearning.BatchIDEQ(""), creativeearning.EligibleAtGTE(from), creativeearning.EligibleAtLT(upto), creativeearning.AmountFenGT(decimal.Zero))))
	} else {
		query.Where(paid)
	}

	rows, err := query.Order(ent.Asc(creativeearning.FieldID)).All(ctx)
	if err != nil {
		return err
	}

	for _, row := range rows {
		w, err := s.Client.CreativeWork.Get(ctx, row.WorkID)
		if err != nil {
			return err
		}

		t, err := s.Client.CreativeTask.Get(ctx, w.TaskID)
		if err != nil {
			return err
		}

		code, err := task.DisplayCode(t.DisplayNumber, t.ProjectCode)
		if err != nil {
			return err
		}

		links, err := s.Client.CreativeLink.Query().Where(creativelink.WorkIDEQ(w.ID)).Order(ent.Asc(creativelink.FieldPlatform)).All(ctx)
		if err != nil {
			return err
		}

		date := app.BusinessDay(row.EligibleAt)
		line := WeekLineDTO{
			ID:           row.ID,
			AssignmentID: w.ID,
			TaskCode:     code,
			UserID:       w.UserID,
			Title:        t.Title,
			Project:      creativeKind(row),
			ProjectName:  t.Project,
			TaskDate:     w.BusinessDate,
			PublishedOn:  app.BusinessDay(row.CreatedAt),
			Creative:     true,
			AmountFen:    row.AmountFen.String(),
			EligibleAt:   &row.EligibleAt,
			Due:          !now.Before(row.EligibleAt),
		}
		for _, link := range links {
			entry := LinkCheck{
				Platform:   link.Platform,
				Handle:     cmp.Or(w.PublishingHandles[link.Platform], link.AuthorAccountID),
				URL:        link.URL,
				Visibility: link.Visibility,
				CheckedAt:  link.GuestCheckedAt,
				Exception:  link.ExceptionAt != nil,
			}
			if entry.Exception {
				entry.Appeal, err = s.exceptionStatus(ctx, link.ID)
				if err != nil {
					return err
				}
			}

			line.Links = append(line.Links, entry)
		}

		exception, err := s.Client.CreativeLink.Query().Where(creativelink.WorkIDEQ(w.ID), creativelink.ExceptionAtNotNil()).Order(ent.Desc(creativelink.FieldVisibility), ent.Desc(creativelink.FieldExceptionAt)).First(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return err
		}

		if exception != nil {
			line.Exception = true
			line.Platform = exception.Platform
			line.URL = exception.URL
			line.AppealStatus, err = s.exceptionStatus(ctx, exception.ID)
			if err != nil {
				return err
			}
		}

		if row.SettlementRejection != "" {
			line.Rejection = row.SettlementRejection
			line.AmountFen = "0"
			line.Due = false
		} else if batch := batches[row.BatchID]; batch != nil {
			date = batch.Through
			line.CreditedAt = &batch.CreatedAt
			line.CreditedBy = operators[batch.CreatorID]
		} else if blocked, err := s.Client.CreativeLink.Query().Where(creativelink.WorkIDEQ(w.ID), creativelink.VisibilityIn(enum.VisibilityUnavailable, enum.VisibilityUnknown)).First(ctx); err == nil {
			line.AmountFen = "0"
			line.Visibility = blocked.Visibility
			line.Platform = blocked.Platform
			line.URL = blocked.URL
		} else if !ent.IsNotFound(err) {
			return err
		} else if line.Due {
			revisions[date] = append(revisions[date], creativeRevision(row))
		}

		if periods[date] == nil {
			periods[date] = newMonthPeriod(schedule, date, now, true)
		}

		periods[date].Due = periods[date].Due || line.Due
		periods[date].Lines = append(periods[date].Lines, line)
	}

	return nil
}
