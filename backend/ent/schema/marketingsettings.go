package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"github.com/shopspring/decimal"
)

const defaultMaxWithdrawalFen = "100000"

type MarketingSettings struct{ ent.Schema }

func (MarketingSettings) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (MarketingSettings) Fields() []ent.Field {
	return []ent.Field{
		field.Bool("quota_per_member").Default(false),
		field.Bool("reprice_pending").Default(false),
		field.String("scope").Unique().Immutable(),

		field.Other("price_fen", decimal.Decimal{}).
			SchemaType(map[string]string{dialect.Postgres: "numeric(24,0)"}),

		field.Bool("price_overridden").Default(false),

		field.Bool("online").Default(true),

		field.Int("daily_limit").Positive().Default(1),

		field.Int("creative_limit").Positive().Default(1),

		field.Enum("distribution_cancel").GoType(enum.CancelPoint("")).Default(string(enum.CancelOff)),

		field.Enum("creative_cancel").GoType(enum.CancelPoint("")).Default(string(enum.CancelOff)),

		field.Bool("cancel_assigned").Default(false),

		field.Bool("reclaim_same").Default(false),

		field.Bool("repeat_appeal").Default(false),

		field.Bool("pay_both").Default(true),

		field.String("announcement").Default(""),

		field.Text("settlement_exception_tip").Default("如果是平台或版权原因下架、不是你自己账号的问题，可以申诉，工作人员核实后照常结算"),

		field.Int("appeal_days").Positive().Default(3),

		field.Int("account_cancel_limit").NonNegative().Default(2),
		field.Int("link_reminder_minutes").Positive().Default(30),
		field.Int("cancel_limit").NonNegative().Default(0),

		field.Int("account_limit").Positive().Default(3),

		field.Other("max_withdrawal_fen", decimal.Decimal{}).
			SchemaType(map[string]string{dialect.Postgres: "numeric(24,0)"}).
			Default(func() decimal.Decimal { return decimal.RequireFromString(defaultMaxWithdrawalFen) }).
			Annotations(entsql.Default(defaultMaxWithdrawalFen)),

		field.Int("withdrawal_start").Range(1, 7).Default(5),

		field.Int("withdrawal_end").Range(1, 7).Default(7),

		field.Bool("allow_mixed_claims").Default(true),

		field.Bool("creative_online").Default(true),

		field.Enum("expiry_mode").
			GoType(enum.MarketingExpiryMode("")).
			Default(string(enum.MarketingExpiryFixedDuration)),

		field.Int("expiry_minutes").Default(60),

		field.Enum("settlement_frequency").
			GoType(enum.SettlementFrequency("")).
			Default(string(enum.SettlementWeekly)),

		field.Int("settlement_weekday").Default(1),

		field.Int("settlement_month_day").Default(1),

		field.String("settlement_clock").Default("00:00"),

		field.Int("settlement_delay_minutes").Default(24 * 60),

		field.String("playback_cutoff_clock").Default("12:00"),

		field.Int("playback_cutoff_minutes").Default(24 * 60),

		field.Int("playback_deferral_periods").Default(1),
	}
}

func (MarketingSettings) Annotations() []schema.Annotation {
	return []schema.Annotation{
		mixin.EnumChecks((MarketingSettings{}).Fields()),
	}
}
