package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type DistributionAccount struct{ ent.Schema }

func (DistributionAccount) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}, mixin.SoftDelete{}}
}

func (DistributionAccount) Fields() []ent.Field {
	return []ent.Field{
		field.String("user_id").Immutable(),
		field.Enum("platform").GoType(enum.Platform("")).Immutable(),
		field.Enum("review_status").GoType(enum.EnrollmentStatus("")).Default(string(enum.EnrollmentApproved)),
		field.String("review_reason").Default(""),
		field.String("enrollment_id").Default(""),
		field.String("account_id").NotEmpty().Immutable(),
		field.String("handle").Default(""),
		field.String("nickname").Default(""),
		field.Strings("tags").Default([]string{}),
	}
}

func (DistributionAccount) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("platform", "account_id").Unique().Annotations(entsql.IndexWhere("NOT deleted")),
		index.Fields("user_id", "platform"),
	}
}
