package creative

import (
	"regexp"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/internal/platform/app"
)

var captionToken = regexp.MustCompile(`[#@][\p{L}\p{M}\p{N}_-]+`)

func validateCaption(requirements, caption string) error {
	tokens := captionToken.FindAllString(caption, -1)
	var missing []string
	for _, item := range strings.Fields(strings.NewReplacer("#", " #", "@", " @").Replace(requirements)) {
		if item == "#" {
			continue
		}

		if !strings.HasPrefix(item, "@") && !strings.HasPrefix(item, "#") {
			item = "#" + item
		}

		if !slices.Contains(tokens, item) && !slices.Contains(missing, item) {
			missing = append(missing, item)
		}
	}

	if len(missing) > 0 {
		return app.Invalid("发布文案缺少：" + strings.Join(missing, "、"))
	}

	return nil
}
