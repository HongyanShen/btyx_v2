package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type TrafficAppeal struct{ ent.Schema }

func (TrafficAppeal) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (TrafficAppeal) Fields() []ent.Field {
	return []ent.Field{
		field.String("submission_id").Immutable(),
		field.String("user_id").Immutable(),
		field.String("explanation").Immutable(),
		field.JSON("files", []string{}).Immutable(),
		field.Enum("status").GoType(enum.AppealStatus("")).Default(string(enum.AppealPending)),
		field.String("reviewer_id").Default(""),
		field.String("reason").Default(""),
	}
}

func (TrafficAppeal) Indexes() []ent.Index {
	return []ent.Index{index.Fields("submission_id", "created_at"), index.Fields("status", "created_at")}
}

func (TrafficAppeal) Annotations() []schema.Annotation {
	return []schema.Annotation{mixin.EnumChecks((TrafficAppeal{}).Fields())}
}
