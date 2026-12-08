package business

import (
	"strings"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/task"
)

func TestDailyLimitAppliesAcrossSelfAndManual(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	login, err := s.DemoLogin(ctx, "quota-1126")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, login.UserID); err != nil {
		t.Fatal(err)
	}

	limit := 2
	if _, err := s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{DailyLimit: &limit}); err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, title := range []string{"任务一", "任务二", "任务三"} {
		version, err := s.CreateTask(ctx, "operator", TaskInput{
			Title:     title,
			Body:      "发布",
			PriceFen:  "750",
			Platforms: []enum.Platform{enum.PlatformDouyin},
		})
		if err != nil {
			t.Fatal(err)
		}

		ids = append(ids, version.TaskID)
	}

	manual, err := s.Assign(ctx, "operator", login.UserID, ids[0], "manual-limit-1126")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.ClaimToday(ctx, login.UserID, "claim-limit-1126"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ClaimToday(ctx, login.UserID, "third-limit-1126"); err == nil {
		t.Fatal("允许超过每日名额")
	}

	if err := s.Revoke(ctx, "operator", manual.ID, "释放一个名额"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ClaimToday(ctx, login.UserID, "third-limit-1126"); err != nil {
		t.Fatal(err)
	}
}

func TestMixedClaimsPolicy(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 28, 15, 59, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	blocked := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "不能再领") {
			t.Fatalf("expected mixed claim conflict, got %v", err)
		}
	}
	userID := func(device string) string {
		t.Helper()
		login, err := s.DemoLogin(ctx, device)
		must(err)
		must(s.PrepareTestUser(ctx, login.UserID))
		return login.UserID
	}
	distributionInput := TaskInput{
		Title:     "分发",
		Body:      "发布",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	}
	version, err := s.CreateTask(ctx, "operator", distributionInput)
	must(err)
	creativeInput := creative.TaskInput{
		ClaimLimit:   3,
		Title:        "创作",
		Requirements: "发布",
		CreationFen:  "100",
		MediaType:    enum.FilePNG,
		Platforms:    []enum.Platform{enum.PlatformDouyin},
		PublishDays:  1,
		StartsAt:     now.Add(-time.Hour),
		EndsAt:       now.Add(time.Hour),
		RewardAt:     now.AddDate(0, 0, 2),
		Tiers: []creative.Tier{{
			Likes:     1,
			RewardFen: "100",
		}},
	}
	id, err := s.Creative.Create(ctx, "operator", creativeInput)
	must(err)
	first := userID("shared-manual-first")
	manual, err := s.Assign(ctx, "operator", first, version.TaskID, "shared-manual-first")
	must(err)
	allow := false
	two := 2
	settings, err := s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{
		AllowMixedClaims: &allow,
		CreativeLimit:    &two,
	})
	must(err)
	if settings.AllowMixedClaims {
		t.Fatal("mixed claims still enabled")
	}

	_, err = s.Creative.Claim(ctx, first, id, "shared-after-manual")
	blocked(err)
	catalog, err := s.Creative.Catalog(ctx, first)
	must(err)
	if !catalog.ClaimedDistributionToday || catalog.AllowMixedClaims || catalog.Used != 0 {
		t.Fatalf("unexpected creative quota: %+v", catalog)
	}

	must(s.Revoke(ctx, "operator", manual.ID, "释放名额"))
	work, err := s.Creative.Claim(ctx, first, id, "shared-after-manual")
	must(err)
	retry, err := s.Creative.Claim(ctx, first, id, "shared-after-manual")
	must(err)
	if retry != work {
		t.Fatal("retry returned a different work")
	}

	_, err = s.ClaimToday(ctx, first, "shared-after-creative")
	blocked(err)
	_, err = s.Assign(ctx, "operator", first, version.TaskID, "shared-manual-retry")
	blocked(err)
	availability, err := s.UserTodayAvailability(ctx, first)
	must(err)
	if !availability.ClaimedCreativeToday || availability.AllowMixedClaims || availability.Used != 0 {
		t.Fatalf("unexpected distribution quota: %+v", availability)
	}

	second := userID("shared-concurrent")
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		_, err := s.ClaimToday(ctx, second, "shared-concurrent-dispatch")
		results <- err
	}()
	go func() {
		<-start
		_, err := s.Creative.Claim(ctx, second, id, "shared-concurrent-creative")
		results <- err
	}()
	close(start)
	left, right := <-results, <-results
	if left != nil {
		left, right = right, left
	}

	must(left)
	blocked(right)

	secondTask, err := s.Creative.Create(ctx, "operator", creativeInput)
	must(err)
	_, err = s.Creative.Claim(ctx, first, secondTask, "same-type-second-task")
	must(err)
	allow = true
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{AllowMixedClaims: &allow})
	must(err)
	nextTask, err := s.CreateTask(ctx, "operator", distributionInput)
	must(err)
	_, err = s.Assign(ctx, "operator", first, nextTask.TaskID, "mixed-after-enable")
	must(err)

	now = now.Add(time.Minute)
	next, err := s.UserTodayAvailability(ctx, first)
	must(err)
	if next.ClaimedCreativeToday || next.Used != 0 {
		t.Fatalf("quota did not reset at Beijing midnight: %+v", next)
	}
}

func TestMemberCancelReleasesQuotaTwicePerAccount(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 7, 15, 59, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	member, err := s.DemoLogin(ctx, "cancelled-daily-quota")
	must(err)
	must(s.PrepareTestUser(ctx, member.UserID))
	reclaim := true
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{ReclaimSame: &reclaim})
	must(err)
	version, err := s.CreateTask(ctx, "operator", TaskInput{
		Title:     "双平台名额",
		Body:      "发布",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu},
	})
	must(err)
	work, err := s.Claim(ctx, member.UserID, version.TaskID, "before-cancel")
	must(err)
	must(s.CancelAssignment(ctx, member.UserID, work.ID))
	must(s.CancelAssignment(ctx, member.UserID, work.ID))

	available, err := s.UserTodayAvailability(ctx, member.UserID)
	must(err)
	if available.Used != 0 || !available.HasContent || len(available.AccountOptions) != 2 {
		t.Fatalf("取消后双平台应释放名额：%+v", available)
	}

	second, err := s.Assign(ctx, "operator", member.UserID, version.TaskID, "after-first")
	must(err)
	must(s.CancelAssignment(ctx, member.UserID, second.ID))
	third, err := s.Claim(ctx, member.UserID, version.TaskID, "after-second")
	must(err)
	if err := s.CancelAssignment(ctx, member.UserID, third.ID); err == nil {
		t.Fatal("第三次取消应拒绝")
	}

	id, err := s.Creative.Create(ctx, "operator", creative.TaskInput{
		Title:        "创作与分发共用账号取消次数",
		Requirements: "上传",
		MediaType:    enum.FileMP4,
		Platforms:    []enum.Platform{enum.PlatformDouyin},
		CreationFen:  "300",
		StartsAt:     now.Add(-time.Hour),
		EndsAt:       now.Add(time.Hour),
	})
	must(err)
	creativeWork, err := s.Creative.Claim(ctx, member.UserID, id, "creative-cross-quota")
	must(err)
	if err := s.Creative.Cancel(ctx, member.UserID, creativeWork); err == nil {
		t.Fatal("分发用完同一抖音号的次数后，创作任务不得再取消")
	}

	now = now.Add(time.Minute)
	must(s.CancelAssignment(ctx, member.UserID, third.ID))
	must(s.Creative.Cancel(ctx, member.UserID, creativeWork))
}
