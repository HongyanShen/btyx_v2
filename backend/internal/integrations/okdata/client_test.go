package okdata

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"testing"
)

func TestAccountInputRecognizesPlatformAndRejectsUnrelatedPages(t *testing.T) {
	for _, test := range []struct {
		platform enum.Platform
		value    string
		valid    bool
	}{
		{enum.PlatformDouyin, "抖音主页 https://v.douyin.com/example/ 复制打开", true},
		{enum.PlatformXiaohongshu, "https://www.xiaohongshu.com/user/profile/example", true},
		{enum.PlatformXiaohongshu, "xiaobai_01", true},
		{enum.PlatformDouyin, "https://example.org/user/123", false},
		{enum.PlatformDouyin, "https://www.douyin.com/video/123", false},
		{enum.PlatformDouyin, "https://www.xiaohongshu.com/user/profile/x", false},
	} {
		_, _, err := accountInput(test.platform, test.value)
		if (err == nil) != test.valid {
			t.Errorf("input %q: %v", test.value, err)
		}
	}
}
