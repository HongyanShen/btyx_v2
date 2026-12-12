package task

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/marketingsettings"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/money"
	"github.com/shopspring/decimal"
)

const marketingScope = "marketing"

type MarketingSettingsDTO struct {
	QuotaPerMember         bool             `json:"quota_per_member"`
	RepricePending         bool             `json:"reprice_pending"`
	DistributionCancel     enum.CancelPoint `json:"distribution_cancel"`
	CreativeCancel         enum.CancelPoint `json:"creative_cancel"`
	CancelAssigned         bool             `json:"cancel_assigned"`
	ReclaimSame            bool             `json:"reclaim_same"`
	RepeatAppeal           bool             `json:"repeat_appeal"`
	Announcement           string           `json:"announcement"`
	SettlementExceptionTip string           `json:"settlement_exception_tip"`
	AppealDays             int              `json:"appeal_days"`
	AccountCancelLimit     int              `json:"account_cancel_limit"`
	LinkReminderMinutes    int              `json:"link_reminder_minutes"`
	CancelLimit            int              `json:"cancel_limit"`
	AccountLimit           int              `json:"account_limit"`
	MaxWithdrawalFen       string           `json:"max_withdrawal_fen"`
	WithdrawalStart        int              `json:"withdrawal_start"`
	WithdrawalEnd          int              `json:"withdrawal_end"`
	AllowMixedClaims       bool             `json:"allow_mixed_claims"`
	DailyLimit             int              `json:"daily_limit"`
	CreativeLimit          int              `json:"creative_limit"`
	CreativeOnline         bool             `json:"creative_online"`

	PriceFen      string                   `json:"price_fen"`
	ExpiryMode    enum.MarketingExpiryMode `json:"expiry_mode"`
	ExpiryMinutes int                      `json:"expiry_minutes"`
	Online        bool                     `json:"online"`
	PriceChanges  []MarketingPriceChange   `json:"price_changes"`
}

type MarketingSettingsInput struct {
	QuotaPerMember         *bool             `json:"quota_per_member,omitempty"`
	RepricePending         *bool             `json:"reprice_pending,omitempty"`
	DistributionCancel     *enum.CancelPoint `json:"distribution_cancel,omitempty"`
	CreativeCancel         *enum.CancelPoint `json:"creative_cancel,omitempty"`
	CancelAssigned         *bool             `json:"cancel_assigned,omitempty"`
	ReclaimSame            *bool             `json:"reclaim_same,omitempty"`
	RepeatAppeal           *bool             `json:"repeat_appeal,omitempty"`
	Announcement           *string           `json:"announcement,omitempty"`
	SettlementExceptionTip *string           `json:"settlement_exception_tip,omitempty"`
	AppealDays             *int              `json:"appeal_days,omitempty"`
	AccountCancelLimit     *int              `json:"account_cancel_limit,omitempty"`
	LinkReminderMinutes    *int              `json:"link_reminder_minutes,omitempty"`
	CancelLimit            *int              `json:"cancel_limit,omitempty"`
	AccountLimit           *int              `json:"account_limit,omitempty"`
	MaxWithdrawalFen       *string           `json:"max_withdrawal_fen,omitempty"`
	WithdrawalStart        *int              `json:"withdrawal_start,omitempty"`
	WithdrawalEnd          *int              `json:"withdrawal_end,omitempty"`
	AllowMixedClaims       *bool             `json:"allow_mixed_claims,omitempty"`
	DailyLimit             *int              `json:"daily_limit,omitempty"`
	CreativeLimit          *int              `json:"creative_limit,omitempty"`
	CreativeOnline         *bool             `json:"creative_online,omitempty"`

	PriceFen      *string                   `json:"price_fen,omitempty"`
	ExpiryMode    *enum.MarketingExpiryMode `json:"expiry_mode,omitempty"`
	ExpiryMinutes *int                      `json:"expiry_minutes,omitempty"`
	Online        *bool                     `json:"online,omitempty"`
}

type MarketingPolicy struct {
	QuotaPerMember         bool
	RepricePending         bool
	DistributionCancel     enum.CancelPoint
	CreativeCancel         enum.CancelPoint
	CancelAssigned         bool
	ReclaimSame            bool
	RepeatAppeal           bool
	PayBoth                bool
	Announcement           string
	SettlementExceptionTip string
	AppealDays             int
	AccountCancelLimit     int
	LinkReminderMinutes    int
	CancelLimit            int
	AccountLimit           int
	MaxWithdrawalFen       decimal.Decimal
	WithdrawalStart        int
	WithdrawalEnd          int
	AllowMixedClaims       bool
	DailyLimit             int
	CreativeLimit          int
	CreativeOnline         bool
	PriceFen               decimal.Decimal
	ExpiryMode             enum.MarketingExpiryMode
	ExpiryMinutes          int
	Online                 bool
	Schedule               MarketingSchedule
	priceOverridden        bool
}

func LoadMarketingPolicy(ctx context.Context, client *ent.Client) (MarketingPolicy, error) {
	record, err := client.MarketingSettings.Query().
		Where(marketingsettings.ScopeEQ(marketingScope)).
		Only(ctx)
	if ent.IsNotFound(err) {
		return MarketingPolicy{
			DistributionCancel:     enum.CancelOff,
			CreativeCancel:         enum.CancelOff,
			CancelAssigned:         false,
			ReclaimSame:            false,
			RepeatAppeal:           false,
			PayBoth:                true,
			SettlementExceptionTip: marketingsettings.DefaultSettlementExceptionTip,
			AppealDays:             3,
			AccountLimit:           3,
			AccountCancelLimit:     2,
			LinkReminderMinutes:    30,
			MaxWithdrawalFen:       marketingsettings.DefaultMaxWithdrawalFen(),
			WithdrawalStart:        marketingsettings.DefaultWithdrawalStart,
			WithdrawalEnd:          7,
			AllowMixedClaims:       true,
			DailyLimit:             1,
			CreativeLimit:          1,
			CreativeOnline:         true,
			PriceFen:               decimal.RequireFromString("750"),
			ExpiryMode:             enum.MarketingExpiryFixedDuration,
			ExpiryMinutes:          60,
			Online:                 true,
			Schedule:               defaultMarketingSchedule(),
		}, nil
	}

	if err != nil {
		return MarketingPolicy{}, err
	}

	return MarketingPolicy{
		QuotaPerMember:         false,
		RepricePending:         record.RepricePending,
		DistributionCancel:     record.DistributionCancel,
		CreativeCancel:         record.CreativeCancel,
		CancelAssigned:         record.CancelAssigned,
		ReclaimSame:            record.ReclaimSame,
		RepeatAppeal:           record.RepeatAppeal,
		PayBoth:                record.PayBoth,
		Announcement:           record.Announcement,
		SettlementExceptionTip: record.SettlementExceptionTip,
		AppealDays:             record.AppealDays,
		AccountCancelLimit:     record.AccountCancelLimit,
		LinkReminderMinutes:    record.LinkReminderMinutes,
		CancelLimit:            record.CancelLimit,
		AccountLimit:           record.AccountLimit,
		MaxWithdrawalFen:       record.MaxWithdrawalFen,
		WithdrawalStart:        record.WithdrawalStart,
		WithdrawalEnd:          record.WithdrawalEnd,
		AllowMixedClaims:       record.AllowMixedClaims,
		DailyLimit:             record.DailyLimit,
		CreativeLimit:          record.CreativeLimit,
		CreativeOnline:         record.CreativeOnline,
		PriceFen:               record.PriceFen,
		ExpiryMode:             record.ExpiryMode,
		ExpiryMinutes:          record.ExpiryMinutes,
		Online:                 record.Online,
		Schedule:               marketingSchedule(record),
		priceOverridden:        record.PriceOverridden,
	}, nil
}

func marketingSchedule(record *ent.MarketingSettings) MarketingSchedule {
	return MarketingSchedule{
		SettlementFrequency:     record.SettlementFrequency,
		SettlementWeekday:       record.SettlementWeekday,
		SettlementMonthDay:      record.SettlementMonthDay,
		SettlementClock:         record.SettlementClock,
		SettlementDelayMinutes:  record.SettlementDelayMinutes,
		PlaybackCutoffClock:     record.PlaybackCutoffClock,
		PlaybackCutoffMinutes:   record.PlaybackCutoffMinutes,
		PlaybackDeferralPeriods: record.PlaybackDeferralPeriods,
	}
}

func (policy MarketingPolicy) AllocationPrice(versionPrice decimal.Decimal) decimal.Decimal {
	if policy.priceOverridden {
		return policy.PriceFen
	}

	return versionPrice
}

func (policy MarketingPolicy) Deadline(start time.Time) time.Time {
	if policy.ExpiryMode == enum.MarketingExpiryEndOfDay {
		local := app.BeijingTime(start)
		year, month, day := local.Date()
		return time.Date(year, month, day+1, 0, 0, 0, 0, local.Location())
	}

	return start.Add(time.Duration(policy.ExpiryMinutes) * time.Minute)
}

func marketingSettingsDTO(ctx context.Context, client *ent.Client, policy MarketingPolicy) (MarketingSettingsDTO, error) {
	changes, err := marketingPriceChanges(ctx, client)
	if err != nil {
		return MarketingSettingsDTO{}, err
	}

	return MarketingSettingsDTO{
		QuotaPerMember:         policy.QuotaPerMember,
		RepricePending:         policy.RepricePending,
		DistributionCancel:     policy.DistributionCancel,
		CreativeCancel:         policy.CreativeCancel,
		CancelAssigned:         policy.CancelAssigned,
		ReclaimSame:            policy.ReclaimSame,
		RepeatAppeal:           policy.RepeatAppeal,
		Announcement:           policy.Announcement,
		SettlementExceptionTip: policy.SettlementExceptionTip,
		AppealDays:             policy.AppealDays,
		AccountCancelLimit:     policy.AccountCancelLimit,
		LinkReminderMinutes:    policy.LinkReminderMinutes,
		CancelLimit:            policy.CancelLimit,
		AccountLimit:           policy.AccountLimit,
		MaxWithdrawalFen:       policy.MaxWithdrawalFen.String(),
		WithdrawalStart:        policy.WithdrawalStart,
		WithdrawalEnd:          policy.WithdrawalEnd,
		AllowMixedClaims:       policy.AllowMixedClaims,
		DailyLimit:             policy.DailyLimit,
		CreativeLimit:          policy.CreativeLimit,
		CreativeOnline:         policy.CreativeOnline,
		PriceFen:               policy.PriceFen.String(),
		ExpiryMode:             policy.ExpiryMode,
		ExpiryMinutes:          policy.ExpiryMinutes,
		Online:                 policy.Online,
		PriceChanges:           changes,
	}, nil
}

func (s *Service) MarketingSettings(ctx context.Context) (MarketingSettingsDTO, error) {
	policy, err := LoadMarketingPolicy(ctx, s.Client)
	if err != nil {
		return MarketingSettingsDTO{}, err
	}

	return marketingSettingsDTO(ctx, s.Client, policy)
}

func (s *Service) UpdateMarketingSettings(ctx context.Context, actorID string, input MarketingSettingsInput) (MarketingSettingsDTO, error) {
	policy, err := s.updateMarketingPolicy(ctx, actorID, input, nil)
	if err != nil {
		return MarketingSettingsDTO{}, err
	}

	return marketingSettingsDTO(ctx, s.Client, policy)
}

func (s *Service) updateMarketingPolicy(ctx context.Context, actorID string, input MarketingSettingsInput, schedule *MarketingSchedule) (MarketingPolicy, error) {
	if input.QuotaPerMember != nil && *input.QuotaPerMember {
		return MarketingPolicy{}, app.Invalid("每日名额按发布账号计算")
	}

	if input.AccountCancelLimit == nil && input.LinkReminderMinutes == nil && input.QuotaPerMember == nil && input.RepricePending == nil && input.SettlementExceptionTip == nil && input.Announcement == nil && input.AppealDays == nil && input.CancelLimit == nil && input.PriceFen == nil && input.ExpiryMode == nil && input.ExpiryMinutes == nil && input.Online == nil && schedule == nil && input.DailyLimit == nil && input.CreativeLimit == nil && input.CreativeOnline == nil && input.AllowMixedClaims == nil && input.MaxWithdrawalFen == nil && input.WithdrawalStart == nil && input.WithdrawalEnd == nil && input.AccountLimit == nil && input.DistributionCancel == nil && input.CreativeCancel == nil && input.CancelAssigned == nil && input.ReclaimSame == nil && input.RepeatAppeal == nil {
		return MarketingPolicy{}, app.Invalid("请填写要修改的营销设置")
	}

	if (input.DailyLimit != nil && *input.DailyLimit < 1) || (input.CreativeLimit != nil && *input.CreativeLimit < 1) {
		return MarketingPolicy{}, app.Invalid("每日领取名额须为正整数")
	}

	if input.SettlementExceptionTip != nil {
		tip := strings.TrimSpace(*input.SettlementExceptionTip)
		input.SettlementExceptionTip = &tip
	}

	if input.Announcement != nil && utf8.RuneCountInString(*input.Announcement) > 240 {
		return MarketingPolicy{}, app.Invalid("公告最多 240 个字")
	}

	if input.AppealDays != nil && (*input.AppealDays < 1 || *input.AppealDays > 365) {
		return MarketingPolicy{}, app.Invalid("申诉处理时限须为 1 到 365 天")
	}

	if input.AccountCancelLimit != nil && *input.AccountCancelLimit < 0 || input.LinkReminderMinutes != nil && (*input.LinkReminderMinutes < 1 || *input.LinkReminderMinutes > maxScheduleMinutes) {
		return MarketingPolicy{}, app.Invalid("请填写有效的取消次数和提醒分钟数")
	}

	if input.CancelLimit != nil && *input.CancelLimit < 0 {
		return MarketingPolicy{}, app.Invalid("每日放弃次数不能为负数")
	}

	if input.AccountLimit != nil && *input.AccountLimit < 1 {
		return MarketingPolicy{}, app.Invalid("每平台账号数量须为正整数")
	}

	if (input.WithdrawalStart == nil) != (input.WithdrawalEnd == nil) || input.WithdrawalStart != nil && (*input.WithdrawalStart < 1 || *input.WithdrawalStart > 7 || *input.WithdrawalEnd < 1 || *input.WithdrawalEnd > 7) {
		return MarketingPolicy{}, app.Invalid("请为提现开放时间选择起止星期")
	}

	if input.DistributionCancel != nil && (!input.DistributionCancel.Valid() || *input.DistributionCancel == enum.CancelBeforeDraft) ||
		input.CreativeCancel != nil && (!input.CreativeCancel.Valid() || *input.CreativeCancel == enum.CancelBeforeScreenshot) {
		return MarketingPolicy{}, app.Invalid("请选择任务类型支持的取消节点")
	}

	price := decimal.RequireFromString("750")
	var maxWithdrawal *decimal.Decimal
	if input.MaxWithdrawalFen != nil {
		amount, err := money.ParseFen(*input.MaxWithdrawalFen)
		if err != nil || amount.LessThan(decimal.RequireFromString(money.MinWithdrawalFen)) {
			return MarketingPolicy{}, app.Invalid("单次提现限额须至少为 0.10 元，最多保留两位小数")
		}

		maxWithdrawal = &amount
	}

	var changes []string
	if input.PriceFen != nil {
		validated, err := money.ParseFen(*input.PriceFen)
		if err != nil || !validated.IsPositive() || validated.GreaterThan(decimal.RequireFromString("50000")) {
			return MarketingPolicy{}, app.Invalid("营销单价须大于 0 元且不超过 500 元")
		}

		price = validated
	}

	expiryMode := input.ExpiryMode
	if expiryMode != nil && !expiryMode.Valid() {
		return MarketingPolicy{}, app.Invalid("失效规则无效")
	}

	if input.ExpiryMinutes != nil {
		minutes := *input.ExpiryMinutes
		if !validMarketingExpiryMinutes(minutes) {
			return MarketingPolicy{}, app.Invalid("固定时长须在 0.5 至 24 小时之间，以半小时为单位")
		}

		if expiryMode == nil {
			fixed := enum.MarketingExpiryFixedDuration
			expiryMode = &fixed
		}

		if *expiryMode != enum.MarketingExpiryFixedDuration {
			return MarketingPolicy{}, app.Invalid("当天截止无需设置固定时长")
		}

	}

	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (MarketingPolicy, error) {
		err := tx.MarketingSettings.Create().
			SetScope(marketingScope).
			SetPriceFen(decimal.RequireFromString("750")).
			OnConflictColumns(marketingsettings.FieldScope).
			Ignore().
			Exec(ctx)
		if err != nil {
			return MarketingPolicy{}, err
		}

		record, err := tx.MarketingSettings.Query().
			Where(marketingsettings.ScopeEQ(marketingScope)).
			ForUpdate().
			Only(ctx)
		if err != nil {
			return MarketingPolicy{}, err
		}

		if expiryMode != nil && *expiryMode == enum.MarketingExpiryFixedDuration &&
			input.ExpiryMinutes == nil && !validMarketingExpiryMinutes(record.ExpiryMinutes) {
			return MarketingPolicy{}, app.Invalid("请设置 0.5 至 24 小时的固定时长")
		}

		if input.ExpiryMinutes != nil && *input.ExpiryMinutes != record.ExpiryMinutes {
			changes = append(changes, fmt.Sprintf("失效时长 %d → %d 分钟", record.ExpiryMinutes, *input.ExpiryMinutes))
		}

		if expiryMode != nil && *expiryMode != record.ExpiryMode {
			label := "固定时长"
			if *expiryMode == enum.MarketingExpiryEndOfDay {
				label = "当天截止（北京时间 24:00）"
			}

			changes = append(changes, "失效规则改为"+label)
		}

		if input.Online != nil && *input.Online != record.Online {
			visibility := "下架营销分发"
			if *input.Online {
				visibility = "上架营销分发"
			}

			changes = append(changes, visibility)
		}

		if input.DailyLimit != nil && *input.DailyLimit != record.DailyLimit {
			changes = append(changes, fmt.Sprintf("分发每日名额 %d → %d", record.DailyLimit, *input.DailyLimit))
		}

		if input.CreativeLimit != nil && *input.CreativeLimit != record.CreativeLimit {
			changes = append(changes, fmt.Sprintf("创作每日名额 %d → %d", record.CreativeLimit, *input.CreativeLimit))
		}

		if input.AllowMixedClaims != nil && *input.AllowMixedClaims != record.AllowMixedClaims {
			changes = append(changes, app.AuditFlag("允许同日领取分发和创作任务", *input.AllowMixedClaims))
		}

		if input.CreativeOnline != nil && *input.CreativeOnline != record.CreativeOnline {
			changes = append(changes, fmt.Sprintf("创作任务开关 %t → %t", record.CreativeOnline, *input.CreativeOnline))
		}

		if input.Announcement != nil && *input.Announcement != record.Announcement {
			changes = append(changes, "更新小程序公告")
		}

		if input.SettlementExceptionTip != nil && *input.SettlementExceptionTip != record.SettlementExceptionTip {
			changes = append(changes, fmt.Sprintf("结算异常提示：%q → %q", record.SettlementExceptionTip, *input.SettlementExceptionTip))
		}

		if input.AppealDays != nil && *input.AppealDays != record.AppealDays {
			changes = append(changes, fmt.Sprintf("申诉处理时限改为%d天", *input.AppealDays))
		}

		if input.AccountCancelLimit != nil && *input.AccountCancelLimit != record.AccountCancelLimit {
			changes = append(changes, fmt.Sprintf("每个发布账号每日可取消 %d 次", *input.AccountCancelLimit))
		}

		if input.LinkReminderMinutes != nil && *input.LinkReminderMinutes != record.LinkReminderMinutes {
			changes = append(changes, fmt.Sprintf("分配后 %d 分钟提醒交链接", *input.LinkReminderMinutes))
		}

		if input.CancelLimit != nil && *input.CancelLimit != record.CancelLimit {
			changes = append(changes, fmt.Sprintf("每天最多放弃%d次（0为不限）", *input.CancelLimit))
		}

		if input.AccountLimit != nil && *input.AccountLimit != record.AccountLimit {
			changes = append(changes, fmt.Sprintf("每平台分发账号上限改为%d", *input.AccountLimit))
		}

		if input.WithdrawalStart != nil && (*input.WithdrawalStart != record.WithdrawalStart || *input.WithdrawalEnd != record.WithdrawalEnd) {
			changes = append(changes, fmt.Sprintf("每周提现时段改为星期%d至星期%d", *input.WithdrawalStart, *input.WithdrawalEnd))
		}

		if input.DistributionCancel != nil && *input.DistributionCancel != record.DistributionCancel {
			changes = append(changes, fmt.Sprintf("分发任务取消节点：%v", *input.DistributionCancel))
		}

		if input.CreativeCancel != nil && *input.CreativeCancel != record.CreativeCancel {
			changes = append(changes, fmt.Sprintf("创作任务取消节点：%v", *input.CreativeCancel))
		}

		if input.CancelAssigned != nil && *input.CancelAssigned != record.CancelAssigned {
			changes = append(changes, fmt.Sprintf("允许取消指派：%v", *input.CancelAssigned))
		}

		if input.ReclaimSame != nil && *input.ReclaimSame != record.ReclaimSame {
			changes = append(changes, fmt.Sprintf("允许重新领取原任务：%v", *input.ReclaimSame))
		}

		if input.RepeatAppeal != nil && *input.RepeatAppeal != record.RepeatAppeal {
			changes = append(changes, fmt.Sprintf("允许重复申诉：%v", *input.RepeatAppeal))
		}

		if input.QuotaPerMember != nil && *input.QuotaPerMember != record.QuotaPerMember {
			changes = append(changes, fmt.Sprintf("按分发员计算名额：%v", *input.QuotaPerMember))
		}

		if input.RepricePending != nil && *input.RepricePending != record.RepricePending {
			changes = append(changes, fmt.Sprintf("调价应用于未入账任务：%v", *input.RepricePending))
		}

		update := tx.MarketingSettings.UpdateOneID(record.ID).
			SetNillableQuotaPerMember(input.QuotaPerMember).
			SetNillableRepricePending(input.RepricePending).
			SetNillableDistributionCancel(input.DistributionCancel).
			SetNillableCreativeCancel(input.CreativeCancel).
			SetNillableCancelAssigned(input.CancelAssigned).
			SetNillableReclaimSame(input.ReclaimSame).
			SetNillableRepeatAppeal(input.RepeatAppeal).
			SetNillableAnnouncement(input.Announcement).
			SetNillableSettlementExceptionTip(input.SettlementExceptionTip).
			SetNillableAppealDays(input.AppealDays).
			SetNillableAccountCancelLimit(input.AccountCancelLimit).
			SetNillableLinkReminderMinutes(input.LinkReminderMinutes).
			SetNillableCancelLimit(input.CancelLimit).
			SetNillableAccountLimit(input.AccountLimit).
			SetNillableWithdrawalStart(input.WithdrawalStart).
			SetNillableWithdrawalEnd(input.WithdrawalEnd).
			SetNillableAllowMixedClaims(input.AllowMixedClaims).
			SetNillableDailyLimit(input.DailyLimit).
			SetNillableCreativeLimit(input.CreativeLimit).
			SetNillableCreativeOnline(input.CreativeOnline).
			SetNillableOnline(input.Online).
			SetNillableExpiryMode(expiryMode).
			SetNillableExpiryMinutes(input.ExpiryMinutes)
		if maxWithdrawal != nil && !record.MaxWithdrawalFen.Equal(*maxWithdrawal) {
			update.SetMaxWithdrawalFen(*maxWithdrawal)
			changes = append(changes, fmt.Sprintf("单次提现限额 %s → %s 元", money.Yuan(record.MaxWithdrawalFen), money.Yuan(*maxWithdrawal)))
		}

		if schedule != nil && *schedule != marketingSchedule(record) {
			update.SetSettlementFrequency(schedule.SettlementFrequency).
				SetSettlementWeekday(schedule.SettlementWeekday).
				SetSettlementMonthDay(schedule.SettlementMonthDay).
				SetSettlementClock(schedule.SettlementClock).
				SetSettlementDelayMinutes(schedule.SettlementDelayMinutes).
				SetPlaybackCutoffClock(schedule.PlaybackCutoffClock).
				SetPlaybackCutoffMinutes(schedule.PlaybackCutoffMinutes).
				SetPlaybackDeferralPeriods(schedule.PlaybackDeferralPeriods)
			changes = append(changes, "时间规则改为"+schedule.auditDetail())
			count, err := reschedulePending(ctx, tx, *schedule)
			if err != nil {
				return MarketingPolicy{}, err
			}

			changes = append(changes, fmt.Sprintf("重排 %d 条未入账记录", count))
		}

		if input.PriceFen != nil {
			update.SetPriceFen(price).SetPriceOverridden(true)
			if !record.PriceFen.Equal(price) {
				change := fmt.Sprintf("每平台单价 %s → %s 分", record.PriceFen.String(), price.String())
				changes = append([]string{change}, changes...)
				reprice := record.RepricePending
				if input.RepricePending != nil {
					reprice = *input.RepricePending
				}

				if reprice {
					_, err := tx.ExecContext(ctx, `UPDATE assignments a SET price_fen=$1 WHERE a.status IN ('in_progress','pending_review','rejected','pending_settlement') AND NOT EXISTS (SELECT 1 FROM submissions s WHERE s.assignment_id=a.id AND s.settlement_id<>'')`, price.String())
					if err != nil {
						return MarketingPolicy{}, err
					}
				}
			}
		}

		if err := update.Exec(ctx); err != nil {
			return MarketingPolicy{}, err
		}

		if len(changes) != 0 {
			if err := app.Audit(ctx, tx, actorID, enum.AuditMarketingSettings, marketingScope, strings.Join(changes, "，"),
				strings.Join(changes, "；")); err != nil {
				return MarketingPolicy{}, err
			}
		}

		return LoadMarketingPolicy(ctx, tx.Client())
	})
}

func beijingWeekday(now time.Time) int {
	return (int(app.BeijingTime(now).Weekday())+6)%7 + 1
}

func (policy MarketingPolicy) WithdrawalOpen(now time.Time) bool {
	weekday := beijingWeekday(now)
	if policy.WithdrawalStart > policy.WithdrawalEnd {
		return weekday >= policy.WithdrawalStart || weekday <= policy.WithdrawalEnd
	}

	return weekday >= policy.WithdrawalStart && weekday <= policy.WithdrawalEnd
}

var weekdays = [...]string{"", "周一", "周二", "周三", "周四", "周五", "周六", "周日"}

func (policy MarketingPolicy) WithdrawalDays() string {
	if policy.WithdrawalStart == policy.WithdrawalEnd {
		return weekdays[policy.WithdrawalStart]
	}

	return weekdays[policy.WithdrawalStart] + "至" + weekdays[policy.WithdrawalEnd]
}

func (policy MarketingPolicy) WithdrawalLabel() string {
	return "每" + policy.WithdrawalDays() + "（北京时间）"
}

func (policy MarketingPolicy) WithdrawalHint(now time.Time) string {
	if policy.WithdrawalOpen(now) {
		return ""
	}

	weekday := beijingWeekday(now)
	prefix := "本"
	if weekday > policy.WithdrawalStart {
		prefix = "下"
	}

	return prefix + weekdays[policy.WithdrawalStart] + "可提现"
}

func validMarketingExpiryMinutes(minutes int) bool {
	return minutes >= 30 && minutes <= 24*60 && minutes%30 == 0
}
