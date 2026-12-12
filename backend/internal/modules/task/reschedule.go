package task

import (
	"context"
	"fmt"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/marketingsettings"
	"baituber.cn/yanxuan/v2/ent/rewardearning"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

// LockSettlementSchedule keeps new rewards, appeal decisions and credits on one
// policy until commit. A table lock also covers a fresh database with no settings row.
func LockSettlementSchedule(ctx context.Context, tx *ent.Tx) error {
	_, err := tx.ExecContext(ctx, "LOCK TABLE marketing_settings IN SHARE MODE")
	return err
}

// Calendar periods follow the date the fee or bonus was earned. A relative
// waiting period starts at allocation and cannot open before the reward exists.
func (schedule MarketingSchedule) CreativeEligibleAt(allocated, earned time.Time) time.Time {
	if schedule.SettlementFrequency == enum.SettlementAfterDelay {
		open := schedule.EligibleAt(allocated, time.Time{})
		if open.After(earned) {
			return open
		}

		return app.BeijingTime(earned)
	}

	return schedule.EligibleAt(earned, time.Time{})
}

type scheduleChange struct {
	id       string
	creative bool
	opens    time.Time
}

// Only eligibility fields are rewritten. A successful settlement appeal keeps
// its own lower bound even when the original allocation belongs to an older period.
func reschedulePending(ctx context.Context, tx *ent.Tx, schedule MarketingSchedule) (int, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT s.id, false, a.created_at, s.created_at, s.settlement_eligible_at, s.eligible_date,
			(SELECT max(p.updated_at) FROM traffic_appeals p WHERE p.submission_id=s.id
			 AND p.creative_work_id='' AND p.revision IN (0,s.revision)
			 AND p.settlement_exception AND p.status='approved')
		FROM submissions s JOIN assignments a ON a.id=s.assignment_id
		WHERE s.settlement_id='' AND s.settlement_rejection='' AND NOT s.settlement_deferred AND s.status<>'invalid'
		UNION ALL
		SELECT e.id, true, w.created_at, e.created_at, e.eligible_at, '',
			(SELECT max(p.updated_at) FROM traffic_appeals p WHERE p.creative_work_id=e.work_id
			 AND p.settlement_exception AND p.status='approved')
		FROM creative_earnings e JOIN creative_works w ON w.id=e.work_id
		WHERE e.batch_id='' AND e.settlement_rejection='' AND NOT e.settlement_deferred
		ORDER BY 2,1`)
	if err != nil {
		return 0, err
	}

	defer rows.Close()
	var changes []scheduleChange
	for rows.Next() {
		var change scheduleChange
		var allocated, earned time.Time
		var previous, appeal *time.Time
		var date string
		if err := rows.Scan(&change.id, &change.creative, &allocated, &earned, &previous, &date, &appeal); err != nil {
			return 0, err
		}

		change.opens = schedule.EligibleAt(allocated, time.Time{})
		if change.creative {
			change.opens = schedule.CreativeEligibleAt(allocated, earned)
		}

		if appeal != nil {
			reopened := schedule.AppealSettlementAt(*appeal)
			if reopened.After(change.opens) {
				change.opens = reopened
			}
		}

		if previous == nil || !previous.Equal(change.opens) || !change.creative && date != app.BusinessDay(change.opens) {
			changes = append(changes, change)
		}
	}

	if err := rows.Err(); err != nil {
		return 0, err
	}

	count := 0
	for _, change := range changes {
		var changed int
		if change.creative {
			changed, err = tx.CreativeEarning.Update().
				Where(creativeearning.IDEQ(change.id), creativeearning.BatchIDEQ("")).
				SetEligibleAt(change.opens).Save(ctx)
		} else {
			changed, err = tx.Submission.Update().
				Where(submission.IDEQ(change.id), submission.SettlementIDEQ(""), submission.StatusNEQ(enum.SubmissionInvalid)).
				SetEligibleDate(app.BusinessDay(change.opens)).
				SetSettlementEligibleAt(change.opens).Save(ctx)
		}

		if err != nil {
			return 0, err
		}

		count += changed
	}

	earnings, err := tx.RewardEarning.Query().Where(rewardearning.BatchIDEQ(""), rewardearning.SettlementRejectionEQ(""), rewardearning.SettlementDeferredEQ(false), rewardearning.KindNEQ(enum.LedgerManualCredit)).All(ctx)
	if err != nil {
		return 0, err
	}

	for _, row := range earnings {
		opens := schedule.CreativeEligibleAt(row.CreatedAt, row.CreatedAt)
		if row.EligibleAt.Equal(opens) {
			continue
		}

		if err := tx.RewardEarning.UpdateOne(row).SetEligibleAt(opens).Exec(ctx); err != nil {
			return 0, err
		}

		count++
	}

	return count, nil
}

func (s *Service) ReschedulePending(ctx context.Context, dailyClock string) (int, error) {
	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (int, error) {
		if _, err := tx.ExecContext(ctx, "LOCK TABLE marketing_settings IN EXCLUSIVE MODE"); err != nil {
			return 0, err
		}

		policy, err := LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return 0, err
		}

		previousClock := policy.Schedule.SettlementClock
		if dailyClock != "" {
			if policy.Schedule.SettlementFrequency != enum.SettlementDaily {
				return 0, app.Conflict("当前配置不是日结，请先核对营销设置")
			}

			policy.Schedule.SettlementClock = dailyClock
			if err := policy.Schedule.validate(); err != nil {
				return 0, err
			}

			if dailyClock != previousClock {
				if err := tx.MarketingSettings.Update().Where(marketingsettings.ScopeEQ(marketingScope)).SetSettlementClock(dailyClock).Exec(ctx); err != nil {
					return 0, err
				}
			}
		}

		count, err := reschedulePending(ctx, tx, policy.Schedule)
		if err != nil || count == 0 && policy.Schedule.SettlementClock == previousClock {
			return count, err
		}

		return count, app.Audit(ctx, tx, "system", enum.AuditMarketingSettings, marketingScope,
			fmt.Sprintf("原开放时间 %s，按%s重排 %d 条未入账记录", previousClock, policy.Schedule.SettlementLabel(), count))
	})
}
