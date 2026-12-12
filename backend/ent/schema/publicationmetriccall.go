package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type PublicationMetricCall struct{ ent.Schema }

func (PublicationMetricCall) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (PublicationMetricCall) Fields() []ent.Field {
	return []ent.Field{
		field.String("publication_id").Immutable(),
		field.String("link_digest").Immutable(),
		field.Bool("views").Immutable(),
		field.String("call_key").Unique().Immutable(),
		field.String("note_id").Immutable(),
		field.String("provider_request_id").Default(""),
		field.String("provider_code").Default(""),
		field.Enum("state").GoType(enum.MetricCallState("")),
		field.Time("retry_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}

func (PublicationMetricCall) Indexes() []ent.Index {
	return []ent.Index{index.Fields("publication_id", "views", "created_at")}
}
