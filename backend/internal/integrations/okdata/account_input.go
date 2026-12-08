package okdata

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

const InputAccountPrefix = "input:"

var xhsProfileID = regexp.MustCompile(`^[a-fA-F0-9]{24}$`)

func ValidHandle(value string) bool {
	return handle.MatchString(value) && strings.Trim(value, "._-") != ""
}

// SharedProfileURL preserves access parameters from a validated platform share.
func SharedProfileURL(platform enum.Platform, raw string) string {
	kind, address, err := accountInput(platform, raw)
	if err != nil || kind != "url" {
		return ""
	}

	return address
}

// InputAccount identifies the submitted handle or profile link without claiming a verified platform identity.
func InputAccount(platform enum.Platform, raw string) (Account, error) {
	kind, value, err := accountInput(platform, raw)
	if err != nil {
		return Account{}, err
	}

	key := InputAccountPrefix + strings.ToLower(value)
	if kind == "id" && (platform == enum.PlatformDouyin && strings.HasPrefix(value, "MS4") || platform == enum.PlatformXiaohongshu && xhsProfileID.MatchString(value)) {
		key = value
	} else if kind == "url" {
		link, err := url.Parse(value)
		if err != nil {
			return Account{}, err
		}

		path := strings.TrimSuffix(link.Path, "/")
		host := strings.ToLower(link.Host)
		value = "https://" + host + path
		switch host {
		case "www.douyin.com", "www.xiaohongshu.com":
			key = path[strings.LastIndex(path, "/")+1:]
		default:
			key = fmt.Sprintf("%surl:%x", InputAccountPrefix, sha256.Sum256([]byte(host+path)))
		}
	}

	return Account{
		ID:       key,
		Username: value,
	}, nil
}
