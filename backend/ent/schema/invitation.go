package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type Invitation struct{ ent.Schema }

func (Invitation) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}}
}

func (Invitation) Fields() []ent.Field {
	return []ent.Field{field.String("inviter_id").Immutable(), field.String("invitee_id").Unique().Immutable(), field.Bool("first_order_completed").Default(false), field.Bool("enrolled").Default(false), field.JSON("commissions", map[string]incentive.Commission{}).Optional()}
}

func (Invitation) Indexes() []ent.Index {
	return []ent.Index{index.Fields("inviter_id")}
}
