package notification

import (
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
)

func TestStationMessageDestinationsAndLegacyCopy(t *testing.T) {
	for _, tc := range []struct{ title, body, card, path, text string }{
		{"发布审核结果", "xhs：rejected 请换成作品链接", "", "/subpackages/task/detail/index?id=work", "小红书发布链接已驳回。 请换成作品链接"},
		{"提现结果", "success", "", "", "提现成功"},
		{"任务内容已更新", "夏日片段", "subpackages/task/creative/index?work=work", "/subpackages/task/creative/index?work=work", "夏日片段"},
		{"营销任务已分配", "work", "", "/subpackages/task/detail/index?id=work", "这项任务已分配给你"},
		{"分发结算已入账", "奖励已进入可提现余额", "", "", "奖励已进入可提现余额"},
	} {
		n := &ent.Notification{
			Title:       tc.title,
			Body:        tc.body,
			ReferenceID: "work",
			Card:        wxnotice.Card{Page: tc.card},
		}
		if got := noticeTaskPath(n); got != tc.path {
			t.Errorf("%s 跳转 %q", tc.title, got)
		}

		if got := noticeBody(n); !strings.Contains(got, tc.text) {
			t.Errorf("%s 正文 %q", tc.title, got)
		}
	}
}
