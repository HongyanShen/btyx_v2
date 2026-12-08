package okdata

import (
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

func TestOfflineAccountKeys(t *testing.T) {
	handle, err := InputAccount(enum.PlatformDouyin, "Example_01")
	if err != nil || handle.ID != "input:example_01" || handle.Username != "Example_01" || handle.Name != "" {
		t.Fatalf("unexpected handle: %+v, %v", handle, err)
	}

	bare, err := InputAccount(enum.PlatformXiaohongshu, "https://xhslink.com/m/AbC")
	if err != nil {
		t.Fatal(err)
	}

	shared, err := InputAccount(enum.PlatformXiaohongshu, "我的主页 https://xhslink.com/m/AbC/?tracking=example#x 复制打开")
	if err != nil || shared != bare || shared.Username != "https://xhslink.com/m/AbC" {
		t.Fatalf("equivalent profile links: %+v, %+v, %v", bare, shared, err)
	}

	for _, invalid := range []string{"...", "name with spaces", "https://www.douyin.com/user/", "https://www.douyin.com/video/123"} {
		if _, err := InputAccount(enum.PlatformDouyin, invalid); err == nil {
			t.Errorf("accepted invalid account %q", invalid)
		}
	}
}
