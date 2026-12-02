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
	if name != "未分项目" && name != "项目" {
		name = strings.TrimSpace(strings.TrimSuffix(name, "项目"))
	}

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

func NextProjectCode(ctx context.Context, tx *ent.Tx, project, category string) (string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		project = "未分项目"
	}

	row, _, err := EnsureProject(ctx, tx, project)
	if err != nil {
		return "", err
	}

	row, err = tx.TaskNumberCounter.UpdateOne(row).AddLastNumber(1).Save(ctx)
	if err != nil {
		return "", err
	}

	if category == "" {
		return fmt.Sprintf("%s-%03d", row.ProjectPrefix, row.LastNumber), nil
	}

	return fmt.Sprintf("%s-%s-%03d", row.ProjectPrefix, category, row.LastNumber), nil
}

// EnsureProject reserves an automatic prefix without consuming a task number.
func EnsureProject(ctx context.Context, tx *ent.Tx, project string) (*ent.TaskNumberCounter, bool, error) {
	if err := lockPrefixes(ctx, tx); err != nil {
		return nil, false, err
	}

	counters := tx.TaskNumberCounter
	name := "project:" + project
	current, err := counters.Query().Where(tasknumbercounter.NameEQ(name)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, false, err
	}

	base := projectInitials(project)
	prefix := base
	for suffix := 2; ; suffix++ {
		owner, err := counters.Query().Where(tasknumbercounter.ProjectPrefixEQ(prefix)).Only(ctx)
		if ent.IsNotFound(err) {
			break
		}

		if err != nil {
			return nil, false, err
		}

		if owner.Name == name {
			return owner, false, nil
		}

		if owner.Name == "retired:"+project+":"+prefix {
			if err := counters.DeleteOne(owner).Exec(ctx); err != nil {
				return nil, false, err
			}

			break
		}

		prefix = base + strconv.Itoa(suffix)
	}

	if current == nil {
		row, err := counters.Create().SetName(name).SetProjectPrefix(prefix).SetLastNumber(0).Save(ctx)
		return row, true, err
	}

	old := current.ProjectPrefix
	row, err := counters.UpdateOne(current).SetProjectPrefix(prefix).Save(ctx)
	if err != nil {
		return nil, false, err
	}

	err = counters.Create().SetName("retired:" + project + ":" + old).SetProjectPrefix(old).SetLastNumber(0).Exec(ctx)
	return row, false, err
}

func lockPrefixes(ctx context.Context, tx *ent.Tx) error {
	counters := tx.TaskNumberCounter
	if err := counters.Create().SetName("project-prefix").SetLastNumber(0).
		OnConflictColumns(tasknumbercounter.FieldName).Ignore().Exec(ctx); err != nil {
		return err
	}

	if _, err := counters.Query().Where(tasknumbercounter.NameEQ("project-prefix")).ForUpdate().Only(ctx); err != nil {
		return err
	}

	return nil
}
