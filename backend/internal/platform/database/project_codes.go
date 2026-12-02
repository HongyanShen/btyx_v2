package database

import (
	"context"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/displaynumber"
)

func backfillProjectCodes(ctx context.Context, client *ent.Client) error {
	tx, err := client.Tx(ctx)
	if err != nil {
		return err
	}

	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
SELECT t.id, COALESCE(v.project, ''), false AS creative, t.created_at
FROM tasks t LEFT JOIN task_versions v ON v.id = t.current_version_id
WHERE COALESCE(t.project_code, '') = ''
UNION ALL
SELECT id, project, true AS creative, created_at FROM creative_tasks
WHERE COALESCE(project_code, '') = ''
ORDER BY created_at, id`)
	if err != nil {
		return err
	}

	type missingTask struct {
		id       string
		project  string
		creative bool
	}
	var missing []missingTask
	for rows.Next() {
		var row missingTask
		var createdAt time.Time
		if err := rows.Scan(&row.id, &row.project, &row.creative, &createdAt); err != nil {
			rows.Close()
			return err
		}

		missing = append(missing, row)
	}

	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}

	for _, row := range missing {
		code, err := displaynumber.NextProjectCode(ctx, tx, row.project, "")
		if err != nil {
			return err
		}

		query := "UPDATE tasks SET project_code = $1 WHERE id = $2 AND COALESCE(project_code, '') = ''"
		if row.creative {
			query = "UPDATE creative_tasks SET project_code = $1 WHERE id = $2 AND COALESCE(project_code, '') = ''"
		}

		if _, err := tx.ExecContext(ctx, query, code, row.id); err != nil {
			return err
		}
	}

	return tx.Commit()
}
