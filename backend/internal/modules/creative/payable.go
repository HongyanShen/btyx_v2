package creative

import (
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"entgo.io/ent/dialect/sql"
)

func PayableWork(q *sql.Selector) {
	l := sql.Table(creativelink.Table)
	q.Where(sql.NotIn(q.C(creativeearning.FieldWorkID), sql.Select(l.C(creativelink.FieldWorkID)).From(l).Where(sql.In(l.C(creativelink.FieldVisibility), enum.VisibilityUnavailable, enum.VisibilityUnknown))))
}
