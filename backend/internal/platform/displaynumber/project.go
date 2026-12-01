package displaynumber

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/tasknumbercounter"
	"github.com/mozillazg/go-pinyin"
)

func projectInitials(name string) string {
	var out strings.Builder
	args := pinyin.NewArgs()
	args.Style = pinyin.FirstLetter
	for _, r := range strings.ToUpper(name) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			out.WriteRune(r)
			continue
		}

		out.WriteString(strings.ToUpper(strings.Join(pinyin.LazyPinyin(string(r), args), "")))
	}

	if out.Len() == 0 {
		return "XM"
	}

	return out.String()
}

func NextProjectCode(ctx context.Context, tx *ent.Tx, project string) (string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		project = "未分项目"
	}

	name := "project:" + project
	counters := tx.TaskNumberCounter
	row, err := counters.Query().Where(tasknumbercounter.NameEQ(name)).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		// Serialize new prefix allocation, including literal names that end in digits.
		if err := counters.Create().SetName("project-prefix").SetLastNumber(0).
			OnConflictColumns(tasknumbercounter.FieldName).Ignore().Exec(ctx); err != nil {
			return "", err
		}

		if _, err := counters.Query().Where(tasknumbercounter.NameEQ("project-prefix")).ForUpdate().Only(ctx); err != nil {
			return "", err
		}

		row, err = counters.Query().Where(tasknumbercounter.NameEQ(name)).ForUpdate().Only(ctx)
		if ent.IsNotFound(err) {
			base := projectInitials(project)
			prefix := base
			for suffix := 2; ; suffix++ {
				exists, err := counters.Query().Where(tasknumbercounter.ProjectPrefixEQ(prefix)).Exist(ctx)
				if err != nil {
					return "", err
				}

				if !exists {
					break
				}

				prefix = base + strconv.Itoa(suffix)
			}

			row, err = counters.Create().SetName(name).SetProjectPrefix(prefix).SetLastNumber(0).Save(ctx)
		}
	}

	if err != nil {
		return "", err
	}

	row, err = counters.UpdateOne(row).AddLastNumber(1).Save(ctx)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s-%03d", row.ProjectPrefix, row.LastNumber), nil
}
