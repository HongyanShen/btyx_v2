package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

type IdentityReservation struct{ ent.Schema }

func (IdentityReservation) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (IdentityReservation) Fields() []ent.Field {
	return []ent.Field{
		field.String("document_key").Immutable().NotEmpty().Unique().Sensitive(),
		field.String("user_id").NotEmpty().Immutable(),
		field.Bool("verified").Default(false),
	}
}
