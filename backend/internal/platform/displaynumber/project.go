package displaynumber

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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

func NextProjectCode(ctx context.Context, tx *ent.Tx, project, category string) (string, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		project = "未分项目"
	}

	name := "project:" + project
	counters := tx.TaskNumberCounter
	row, err := counters.Query().Where(tasknumbercounter.NameEQ(name)).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		// Serialize new prefix allocation, including literal names that end in digits.
		if err := lockPrefixes(ctx, tx); err != nil {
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

	return fmt.Sprintf("%s-%s%03d", row.ProjectPrefix, category, row.LastNumber), nil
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

var ErrInvalidPrefix = errors.New("请填写项目名称及 1–20 位英文字母或数字缩写")
var ErrOccupiedPrefix = errors.New("该缩写已由其他项目使用")

var validPrefix = regexp.MustCompile(`^[A-Z0-9]{1,20}$`)

func SetProjectPrefix(ctx context.Context, tx *ent.Tx, project, prefix string) error {
	project = strings.TrimSpace(project)
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if project == "" || len([]rune(project)) > 128 || !validPrefix.MatchString(prefix) {
		return ErrInvalidPrefix
	}

	if err := lockPrefixes(ctx, tx); err != nil {
		return err
	}

	counters := tx.TaskNumberCounter
	name := "project:" + project
	row, err := counters.Query().Where(tasknumbercounter.NameEQ(name)).ForUpdate().Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}

	if row != nil && row.ProjectPrefix == prefix {
		return nil
	}

	occupied, err := counters.Query().Where(tasknumbercounter.ProjectPrefixEQ(prefix)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}

	if occupied != nil {
		if occupied.Name != "retired:"+project+":"+prefix {
			return ErrOccupiedPrefix
		}

		if err := counters.DeleteOne(occupied).Exec(ctx); err != nil {
			return err
		}
	}

	if row == nil {
		return counters.Create().SetName(name).SetProjectPrefix(prefix).SetLastNumber(0).Exec(ctx)
	}

	if err := counters.UpdateOne(row).SetProjectPrefix(prefix).Exec(ctx); err != nil {
		return err
	}

	return counters.Create().SetName("retired:" + project + ":" + row.ProjectPrefix).SetProjectPrefix(row.ProjectPrefix).SetLastNumber(0).Exec(ctx)
}
