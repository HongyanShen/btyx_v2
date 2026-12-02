package task

import (
	"context"
	"strings"
	"unicode/utf8"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/displaynumber"
)

func (s *Service) ProjectNames(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT project FROM (
        SELECT substr(name,9) AS project FROM task_number_counters WHERE name LIKE 'project:%'
        UNION SELECT v.project FROM task_versions v JOIN tasks t ON t.current_version_id=v.id WHERE NOT t.deleted
        UNION SELECT project FROM creative_tasks
    ) projects WHERE project <> '' ORDER BY project`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}

		names = append(names, name)
	}

	return names, rows.Err()
}

func (s *Service) AddProject(ctx context.Context, actor, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 128 {
		return "", app.Invalid("请填写 1 至 128 个字符的项目名称")
	}

	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (string, error) {
		_, created, err := displaynumber.EnsureProject(ctx, tx, name)
		if err != nil || !created {
			return name, err
		}

		return name, app.Audit(ctx, tx, actor, enum.AuditMarketingSettings, name, "新增项目", name)
	})
}
