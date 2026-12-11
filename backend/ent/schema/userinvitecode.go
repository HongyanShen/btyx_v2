package schema

import (
	"regexp"

	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// The primary key is the owner's user ID. Codes stay reserved for old shares.
type UserInviteCode struct{ ent.Schema }

func (UserInviteCode) Mixin() []ent.Mixin {
	return []ent.Mixin{mixin.Base{}}
}

func (UserInviteCode) Fields() []ent.Field {
	return []ent.Field{
		field.String("code").
			MaxLen(4).
			Match(regexp.MustCompile("^[0-9A-Za-z]{4}$")).
			Immutable().
			Unique(),
	}
}
