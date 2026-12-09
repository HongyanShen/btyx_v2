package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

type CreatorMonth struct{ ent.Schema }

func (CreatorMonth) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}}
}

func (CreatorMonth) Fields() []ent.Field {
	return []ent.Field{field.String("month").Unique().Immutable(), field.String("operator_id").Immutable(), field.JSON("rules", incentive.Rules{}).Immutable(), field.JSON("board", incentive.Board{}).Immutable()}
}
