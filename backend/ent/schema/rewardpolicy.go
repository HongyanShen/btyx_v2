package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

type RewardPolicy struct{ ent.Schema }

func (RewardPolicy) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (RewardPolicy) Fields() []ent.Field {
	return []ent.Field{field.String("scope").Unique().Immutable(), field.JSON("rules", incentive.Rules{})}
}
