package business

import (
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
)

func TestSettlementExceptionTipFollowsCurrentSettings(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	login, err := s.DemoLogin(ctx, "settlement-tip-test")
	must(err)
	must(s.PrepareTestUser(ctx, login.UserID))
	_, err = s.CreateTask(ctx, "operator", TaskInput{
		Title:     "结算提示验收",
		Body:      "发布要求",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	})
	must(err)
	work, err := s.ClaimToday(ctx, login.UserID, "tip-test-claim")
	must(err)
	check := func(want string) {
		t.Helper()
		settings, err := s.MarketingSettings(ctx)
		must(err)
		detail, err := s.Assignment(ctx, login.UserID, work.ID)
		must(err)
		catalog, err := s.Creative.Catalog(ctx, login.UserID)
		must(err)
		if detail.AppealDays != settings.AppealDays || catalog.AppealDays != settings.AppealDays {
			t.Fatal("两类任务的申诉弹框必须使用运营设置的处理时限")
		}

		if settings.SettlementExceptionTip != want || detail.SettlementExceptionTip != want || catalog.SettlementExceptionTip != want {
			t.Fatalf("expected settings and both task types to return %q", want)
		}
	}

	check("如果是平台或版权原因下架、不是你自己账号的问题，可以申诉，工作人员核实后照常结算")
	const custom = "请附上平台通知截图。"
	for _, tip := range []string{"  " + custom + "  ", custom, "  "} {
		_, err := s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{SettlementExceptionTip: &tip})
		must(err)
		check(strings.TrimSpace(tip))
	}

	days := 5
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{AppealDays: &days})
	must(err)
	check("")
	history, _, err := s.MarketingHistory(ctx, 1)
	must(err)
	var changes []string
	for _, entry := range history {
		if strings.Contains(entry.Change, "结算异常提示") {
			changes = append(changes, entry.Change)
		}
	}

	if len(changes) != 2 || !strings.Contains(changes[0], custom) || !strings.Contains(changes[1], custom) {
		t.Fatalf("expected two changes with old and new text: %v", changes)
	}
}
