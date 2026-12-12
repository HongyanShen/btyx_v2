package settlement

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/rewardearning"
	"baituber.cn/yanxuan/v2/ent/wallet"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
	"github.com/shopspring/decimal"
	"time"
)

func rewardRevision(row *ent.RewardEarning) string {
	return "reward:" + row.ID + ":" + row.AmountFen.String() + ":" + row.EligibleAt.UTC().Format(time.RFC3339Nano)
}

func pendingRewards(ctx context.Context, client *ent.Client, through string, now time.Time, exact bool) ([]*ent.RewardEarning, error) {
	day, err := time.ParseInLocation(time.DateOnly, through, app.BeijingTime(now).Location())
	if err != nil {
		return nil, err
	}

	query := client.RewardEarning.Query().Where(rewardearning.SettlementRejectionEQ(""), rewardearning.BatchIDEQ(""), rewardearning.EligibleAtLTE(now), rewardearning.EligibleAtLT(day.AddDate(0, 0, 1)))
	if exact {
		query.Where(rewardearning.EligibleAtGTE(day))
	}

	return query.Order(ent.Asc(rewardearning.FieldID)).Limit(1001).All(ctx)
}

func lockRewards(ctx context.Context, tx *ent.Tx, lines []SettlementPreviewLine) error {
	var ids []string
	for _, line := range lines {
		if line.Reward {
			ids = append(ids, line.SubmissionID)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	_, err := tx.RewardEarning.Query().Where(rewardearning.IDIn(ids...)).Order(ent.Asc(rewardearning.FieldID)).ForUpdate().All(ctx)
	return err
}

func creditReward(ctx context.Context, tx *ent.Tx, batch string, line SettlementPreviewLine, now time.Time) (decimal.Decimal, error) {
	row, err := tx.RewardEarning.Get(ctx, line.SubmissionID)
	if err != nil {
		return decimal.Zero, err
	}

	if row.BatchID != "" || row.EligibleAt.After(now) || rewardRevision(row) != line.revision {
		return decimal.Zero, app.Conflict("奖励已变化，请重新核对")
	}

	amount := decimal.RequireFromString(line.AmountFen)

	account, err := tx.Wallet.Query().Where(wallet.UserIDEQ(row.UserID)).Only(ctx)
	if err != nil {
		return decimal.Zero, err
	}

	if err := tx.LedgerEntry.Create().
		SetUserID(row.UserID).
		SetBusinessKey(row.BusinessKey).
		SetReferenceID(row.ReferenceID).
		SetKind(row.Kind).
		SetReason(row.Reason).
		SetAmountFen(amount).
		Exec(ctx); err != nil {
		return decimal.Zero, err
	}

	if err := tx.Wallet.UpdateOne(account).SetAvailableFen(account.AvailableFen.Add(amount)).Exec(ctx); err != nil {
		return decimal.Zero, err
	}

	return amount, tx.RewardEarning.UpdateOne(row).SetAmountFen(amount).SetBatchID(batch).Exec(ctx)
}

func (s *Service) monthRewards(ctx context.Context, start, end string, periods map[string]*WeekDTO, schedule task.MarketingSchedule, now time.Time, access MonthAccess, revisions map[string][]string, batches map[string]*ent.SettlementBatch, operators map[string]string) error {
	from, _ := time.ParseInLocation(time.DateOnly, start, now.Location())
	upto, _ := time.ParseInLocation(time.DateOnly, end, now.Location())
	ids := make([]string, 0, len(batches))
	for id := range batches {
		ids = append(ids, id)
	}

	query := s.Client.RewardEarning.Query()
	paid := rewardearning.BatchIDIn(ids...)
	if access.Pending {
		query.Where(rewardearning.Or(paid, rewardearning.And(rewardearning.BatchIDEQ(""), rewardearning.EligibleAtGTE(from), rewardearning.EligibleAtLT(upto), rewardearning.AmountFenGT(decimal.Zero))))
	} else {
		query.Where(paid)
	}

	rows, err := query.Order(ent.Asc(rewardearning.FieldID)).All(ctx)
	if err != nil {
		return err
	}

	for _, row := range rows {
		date := app.BusinessDay(row.EligibleAt)
		line := WeekLineDTO{
			ID:           row.ID,
			AssignmentID: row.ID,
			UserID:       row.UserID,
			Title:        row.Reason,
			Project:      row.Reason,
			TaskDate:     app.BusinessDay(row.CreatedAt),
			PublishedOn:  app.BusinessDay(row.CreatedAt),
			Reward:       true,
			RewardKind:   row.Kind,
			AmountFen:    row.AmountFen.String(),
			EligibleAt:   &row.EligibleAt,
			Due:          !now.Before(row.EligibleAt),
		}
		if row.Kind == enum.LedgerManualCredit {
			line.Project = "人工补发"
		}

		if row.SettlementRejection != "" {
			line.Rejection = row.SettlementRejection
			line.AmountFen = "0"
			line.Due = false
		} else if batch := batches[row.BatchID]; batch != nil {
			date = batch.Through
			line.CreditedAt = &batch.CreatedAt
			line.CreditedBy = operators[batch.CreatorID]
		} else if line.Due {
			revisions[date] = append(revisions[date], rewardRevision(row))
		}

		if periods[date] == nil {
			periods[date] = newMonthPeriod(schedule, date, now, true)
		}

		periods[date].Due = periods[date].Due || line.Due
		periods[date].Lines = append(periods[date].Lines, line)
	}

	return nil
}
