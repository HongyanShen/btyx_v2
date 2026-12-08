package task

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"testing"
)

func TestAllRequiredPlatformsNeedAnAvailableAccount(t *testing.T) {
	required := []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu}
	options := []PublishingOption{{
		ID:        "a",
		Platform:  enum.PlatformDouyin,
		AccountID: "creator",
		Remaining: 1,
	}}
	if _, _, _, err := ChoosePublishingAccounts(required, options, nil); err == nil {
		t.Fatal("双平台任务必须具备两个平台的账号")
	}
}
