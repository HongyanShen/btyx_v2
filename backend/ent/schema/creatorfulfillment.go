package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type CreatorFulfillment struct{ ent.Schema }

func (CreatorFulfillment) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}}
}

func (CreatorFulfillment) Fields() []ent.Field {
	return []ent.Field{
		field.String("month").Immutable(),
		field.String("mode").Immutable(),
		field.String("user_id").Immutable(),
		field.String("nickname").Immutable(),
		field.JSON("prize", incentive.Prize{}).Immutable(),
		field.Time("fulfilled_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.String("operator_id").Default(""),
	}
}

func (CreatorFulfillment) Indexes() []ent.Index {
	return []ent.Index{index.Fields("month", "mode", "user_id").Unique()}
}
