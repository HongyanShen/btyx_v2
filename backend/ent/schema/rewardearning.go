package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/shopspring/decimal"
)

type RewardEarning struct{ ent.Schema }

func (RewardEarning) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (RewardEarning) Fields() []ent.Field {
	return []ent.Field{
		field.Bool("settlement_deferred").Default(false),
		field.String("settlement_rejection").Default(""),
		field.String("business_key").Unique().Immutable(),
		field.String("reference_id").Immutable(),
		field.String("reason").Immutable(),

		field.String("user_id"),

		field.Enum("kind").GoType(enum.LedgerKind("")),

		field.Other("amount_fen", decimal.Decimal{}).SchemaType(map[string]string{dialect.Postgres: "numeric(24,0)"}),

		field.Time("eligible_at").SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),

		field.String("batch_id").Default(""),
	}
}

func (RewardEarning) Indexes() []ent.Index {
	return []ent.Index{index.Fields("batch_id", "eligible_at"), index.Fields("user_id", "kind")}
}
