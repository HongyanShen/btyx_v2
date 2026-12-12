package schema

import (
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type CreativeLink struct{ ent.Schema }

func (CreativeLink) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}, mixin.Mutable{}}
}

func (CreativeLink) Fields() []ent.Field {
	return []ent.Field{
		field.Int("playback_count").Optional().Nillable(),
		field.String("work_id"),
		field.Enum("review_status").GoType(enum.SubmissionStatus("")).Default(string(enum.SubmissionApproved)),
		field.Int("review_revision").Positive().Default(1),
		field.String("review_reason").Default(""),

		field.Enum("platform").GoType(enum.Platform("")),

		field.Int("observed_likes").Optional().Nillable(),
		field.Int("observed_comments").Optional().Nillable(),
		field.Int("observed_favorites").Optional().Nillable(),
		field.String("author_account_id").Optional(),
		field.Time("published_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("guest_checked_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Time("exception_at").Optional().Nillable().SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.Enum("visibility").GoType(enum.Visibility("")).Default(string(enum.VisibilityUnchecked)),
		field.String("url"),

		field.String("screenshot").Default(""),

		field.String("evidence_reason").Default(""),

		field.Int("likes").NonNegative().Optional().Nillable(),
	}
}

func (CreativeLink) Indexes() []ent.Index {
	return []ent.Index{index.Fields("work_id", "platform").Unique()}
}

func (CreativeLink) Annotations() []schema.Annotation {
	return []schema.Annotation{mixin.EnumChecks((CreativeLink{}).Fields())}
}
