package submission

import (
	"net/url"
	"regexp"
	"strings"

	"baituber.cn/yanxuan/v2/internal/domain/enum"

	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func workKey(platform enum.Platform, raw string) (string, error) {
	return WorkKey(platform, raw)
}

var douyinWorkPath = regexp.MustCompile(`^/(video|note)/[0-9]+/?$`)
var noteWorkPath = regexp.MustCompile(`^/(explore|discovery/item)/[a-zA-Z0-9_-]+/?$`)
var douyinSharePath = regexp.MustCompile(`^/[a-zA-Z0-9_-]+/?$`)
var noteSharePath = regexp.MustCompile(`^/([ao]/)?[a-zA-Z0-9_-]+/?$`)

func WorkKey(platform enum.Platform, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, " \\\t\r\n") {
		return "", app.Invalid("请提供 HTTPS 平台作品链接")
	}

	host := strings.ToLower(u.Host)
	path := u.EscapedPath()
	isDouyin := platform == enum.PlatformDouyin &&
		(host == "v.douyin.com" && douyinSharePath.MatchString(path) || host == "www.douyin.com" && douyinWorkPath.MatchString(path))
	isXiaohongshu := platform == enum.PlatformXiaohongshu &&
		((host == "xhslink.cn" || host == "xhslink.com") && noteSharePath.MatchString(path) || host == "www.xiaohongshu.com" && noteWorkPath.MatchString(path))
	if !isDouyin && !isXiaohongshu {
		return "", app.Invalid("请填写对应平台的作品链接")
	}

	return host + strings.TrimRight(u.Path, "/"), nil
}
