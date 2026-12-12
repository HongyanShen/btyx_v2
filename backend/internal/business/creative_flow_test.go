package business

import (
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
	"context"
	"github.com/shopspring/decimal"
	"strings"
	"testing"
	"time"
)

func TestCreativeOperatorRewardAndCredit(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 2, 2, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	login, err := s.DemoLogin(ctx, "creative-flow")
	must(err)
	uid := login.UserID
	must(s.PrepareTestUser(ctx, uid))
	nameCipher, err := s.Encrypt("测试实名")
	must(err)
	must(s.Client.UserVerification.Create().SetUserID(uid).SetNameCipher(nameCipher).SetVerifiedAt(now).Exec(ctx))
	newFile := func() string {
		t.Helper()
		row, err := s.Client.FileObject.Create().
			SetOwnerID(uid).
			SetName("test.png").
			SetMediaType(enum.FilePNG).
			SetSize(10).
			Save(ctx)
		must(err)
		return row.ID
	}
	rewardUntil := now.Add(26 * time.Hour)
	in := creative.TaskInput{
		RewardUntil:  &rewardUntil,
		Title:        "双平台创作",
		ClaimLimit:   1,
		Project:      "后会有期",
		Requirements: "按主题发布",
		MediaType:    enum.FilePNG,
		CreationFen:  "4000",
		PublishDays:  1,
		StartsAt:     now.Add(-time.Hour),
		EndsAt:       now.Add(time.Hour),
		RewardAt:     now.Add(24 * time.Hour),
		Platforms:    []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu},
		Tiers: []creative.Tier{{
			Likes:     3000,
			RewardFen: "26600",
		}},
	}
	id, err := s.Creative.Create(ctx, "operator", in)
	must(err)
	work, err := s.Creative.Claim(ctx, uid, id, "creative-claim-1126")
	must(err)
	checkParticipant := func(step, status string, accountCount int) {
		t.Helper()
		list, err := s.Creative.Participants(ctx, id)
		must(err)
		if len(list.Rows) != 1 || list.Rows[0].RealName != "测试实名" || list.Rows[0].Step != step || list.Rows[0].Status != status || len(list.Rows[0].Accounts) != accountCount {
			t.Fatalf("领取明细与履约进度不一致，预期 %s / %s / %d 个账号，实际 %+v", step, status, accountCount, list.Rows)
		}
	}
	checkParticipant("领取", "已领取", 2)
	remindAndCheck := func(kind enum.CreativeReminder, note, message string) {
		t.Helper()
		key := NewID()
		input := creative.ReminderInput{
			Kind:    kind,
			Note:    note,
			Preview: in.Title + "：" + message,
		}
		must(s.Creative.Remind(ctx, "operator", work, key, input))
		must(s.Creative.Remind(ctx, "operator", work, key, input))
		notices, err := s.Notifications(ctx, uid)
		must(err)
		count := 0
		for _, notice := range notices {
			if notice.Title == "创作任务催办" && notice.Body == input.Preview && notice.TaskPath == "/subpackages/task/creative/index?work="+work {
				count++
			}
		}

		if count != 1 {
			t.Fatalf("预期一次指向当前任务的催办通知，实际 %d：%s", count, message)
		}
	}
	remindAndCheck(enum.RemindSubmit, "附上发布文案", "请按任务要求提交作品和发布文案，方便运营审核。\n补充说明：附上发布文案")
	claimedAt := now
	now = in.EndsAt
	roster, err := s.Creative.Participants(ctx, id)
	must(err)
	if !roster.Rows[0].CanRemind {
		t.Fatal("投稿截止、尚未结算时应可发送自定义催办")
	}

	remindAndCheck(enum.RemindCustom, "请联系运营核对进度", "请联系运营核对进度")

	now = claimedAt
	other, err := s.DemoLogin(ctx, "creative-second-claimant")
	must(err)
	must(s.PrepareTestUser(ctx, other.UserID))
	if _, err := s.Creative.Claim(ctx, other.UserID, id, "creative-second-claim"); err == nil {
		t.Fatal("创作任务已满员仍可领取")
	}

	off := false
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{CreativeOnline: &off})
	must(err)
	// Older claimed works kept a per-platform component in their price snapshot.
	must(s.Client.CreativeWork.UpdateOneID(work).SetPublishFen(decimal.NewFromInt(750)).Exec(ctx))
	legacy, err := s.Creative.Catalog(ctx, uid)
	must(err)
	if len(legacy.Mine) != 1 || legacy.Mine[0].Task.CreationFen != "5500" || legacy.Mine[0].Task.PublishFen != "0" {
		t.Fatal("历史任务应返回约定总额作为单项创作费")
	}

	must(s.Client.CreativeWork.UpdateOneID(work).SetPublishFen(decimal.Zero).Exec(ctx))
	cat, err := s.Creative.Catalog(ctx, uid)
	must(err)
	if cat.Online || len(cat.Tasks) != 0 || len(cat.Mine) != 1 {
		t.Fatal("关闭后应仅保留已领取任务")
	}

	if code := cat.Mine[0].Task.TaskCode; code != "HHYQ-C-001" {
		t.Fatalf("unexpected creative task code %q", code)
	}

	next, err := s.CreateTask(ctx, "operator", TaskInput{
		Project:   in.Project,
		Title:     "同项目分发",
		Body:      "按要求发布",
		Platforms: []enum.Platform{enum.PlatformDouyin},
		PriceFen:  "750",
	})
	must(err)
	if next.TaskCode != "HHYQ-F-002" {
		t.Fatal("创作与分发应使用同一个项目流水", next.TaskCode)
	}

	draft := creative.SubmitInput{
		Files:    []string{newFile()},
		CopyText: "创作文案",
	}
	must(s.Creative.Submit(ctx, uid, work, draft))
	stale := creative.ReminderInput{
		Kind:    enum.RemindSubmit,
		Preview: in.Title + "：请按任务要求提交作品和发布文案，方便运营审核。",
	}
	if err := s.Creative.Remind(ctx, "operator", work, NewID(), stale); err == nil {
		t.Fatal("作品待审核时仍能发送旧的交稿提醒")
	}

	remindAndCheck(enum.RemindCustom, "运营正在审核作品", "运营正在审核作品")

	must(s.Creative.Review(ctx, "operator", work, creative.ReviewInput{
		Revision: 1,
		Reason:   "补充话题",
	}))
	draft.Revision = 1
	remindAndCheck(enum.RemindRevise, "", "请按审核意见修改后重新提交。上次驳回原因：补充话题")
	must(s.Creative.Submit(ctx, uid, work, draft))
	must(s.Creative.Review(ctx, "operator", work, creative.ReviewInput{
		Revision: 2,
		Reason:   "需要复核",
	}))
	appeal := creative.AppealInput{
		Revision: 2,
		AppealInput: submission.AppealInput{
			Explanation: "请复核作品",
			Files:       draft.Files,
		},
	}
	if err := s.Creative.SubmitAppeal(ctx, other.UserID, work, appeal); err == nil {
		t.Fatal("其他人可以申诉此作品")
	}

	if err := s.Creative.SubmitAppeal(ctx, uid, work, appeal); err == nil {
		t.Fatal("作品驳回仍可申诉")
	}

	draft.Revision = 2
	must(s.Creative.Submit(ctx, uid, work, draft))
	must(s.Creative.Review(ctx, "operator", work, creative.ReviewInput{Revision: 3,
		Approve: true}))
	remindAndCheck(enum.RemindLinks, "", "请提交抖音、小红书的作品链接。")

	beforeLinks, err := s.Wallet(ctx, uid)
	must(err)
	if beforeLinks.PendingFen != "0" || beforeLinks.AvailableFen != "0" {
		t.Fatal("未发布作品提前入账")
	}

	links := creative.LinksInput{Links: []creative.PublishedLink{{
		Platform: enum.PlatformDouyin,
		URL:      "https://v.douyin.com/sample/",
	}, {
		Platform: enum.PlatformXiaohongshu,
		URL:      "https://xhslink.cn/o/sample",
	}}}
	for _, link := range links.Links {
		must(okdatafixture.Register(ctx, s.Accounts, uid, link.Platform, link.URL))
	}

	if err := s.Creative.Links(ctx, uid, work, creative.LinksInput{Links: links.Links[:1]}); err == nil {
		t.Fatal("缺一个平台仍允许申诉作品结算")
	}

	settings, err := s.DistributionSettings(ctx)
	must(err)
	settings.Schedule.SettlementFrequency = enum.SettlementDaily
	settings.Schedule.SettlementClock = "17:55"
	_, err = s.UpdateDistributionSettings(ctx, "operator", settings)
	must(err)
	must(s.Creative.Links(ctx, uid, work, links))
	if count, err := s.Client.CreativeEarning.Query().Count(ctx); err != nil || count != 0 {
		t.Fatalf("创作链接尚未审核就生成结算条目：%d, %v", count, err)
	}

	must(s.Creative.Review(ctx, "operator", work, creative.ReviewInput{
		Platform: enum.PlatformDouyin,
		Revision: 1,
		Approve:  true,
	}))
	reject := creative.ReviewInput{
		Platform: enum.PlatformXiaohongshu,
		Revision: 1,
		Reason:   "链接与作品不符",
	}
	if err := s.Creative.Review(ctx, "operator", work, creative.ReviewInput{
		Platform: enum.PlatformXiaohongshu,
		Revision: 1,
	}); err == nil {
		t.Fatal("空理由驳回了发布链接")
	}

	must(s.Creative.Review(ctx, "operator", work, reject))
	must(s.Creative.Review(ctx, "operator", work, reject))
	notices, err := s.Notifications(ctx, uid)
	must(err)
	var reviewNotices int
	for _, notice := range notices {
		if notice.Title == "创作链接审核结果" {
			reviewNotices++
			if !strings.Contains(notice.TaskPath, work) || (!strings.Contains(notice.Body, "抖音") && !strings.Contains(notice.Body, "链接与作品不符")) {
				t.Fatal("审核消息缺少任务入口或审核结果", notice)
			}
		}
	}

	if reviewNotices != 2 {
		t.Fatalf("审核结果应仅通知两次，实际 %d", reviewNotices)
	}

	resubmit := links.Links[1]
	resubmit.Revision = 1
	must(s.Creative.Links(ctx, uid, work, creative.LinksInput{Links: []creative.PublishedLink{resubmit}}))
	if err := s.Creative.Review(ctx, "operator", work, reject); err == nil {
		t.Fatal("旧版本审核覆盖了重交的链接")
	}

	approved := creative.ReviewInput{
		Platform: enum.PlatformXiaohongshu,
		Revision: 2,
		Approve:  true,
	}
	must(s.Creative.Review(ctx, "operator", work, approved))
	must(s.Creative.Review(ctx, "operator", work, approved))
	earning, err := s.Client.CreativeEarning.Query().Only(ctx)
	must(err)
	if !earning.EligibleAt.Equal(time.Date(2026, 11, 2, 9, 55, 0, 0, time.UTC)) {
		t.Fatalf("创作费未按日结开放：%v", earning.EligibleAt)
	}

	must(s.Creative.Links(ctx, uid, work, creative.LinksInput{Links: []creative.PublishedLink{resubmit}}))
	checkParticipant("链接审核", "链接已通过", 2)
	remindAndCheck(enum.RemindVisible, "", "请将抖音、小红书作品保持公开至北京时间2026-11-03 10:00，以便核验。")

	first := 6800
	second := 1200
	award := creative.AwardInput{Links: []creative.PlatformLikes{{
		Platform: enum.PlatformDouyin,
		Likes:    &first,
	}, {
		Platform: enum.PlatformXiaohongshu,
		Likes:    &second,
	}}}
	if s.Creative.Award(ctx, "operator", work, award) == nil {
		t.Fatal("未到兑奖时间就核定了奖励")
	}

	must(s.Creative.SaveLikes(ctx, "operator", work, award.Links[0]))
	must(s.Creative.SaveLikes(ctx, "operator", work, award.Links[0]))
	row, err := s.Client.CreativeLink.Query().
		Where(creativelink.WorkIDEQ(work), creativelink.PlatformEQ(enum.PlatformDouyin)).
		Only(ctx)
	must(err)
	if row.Likes == nil || *row.Likes != first {
		t.Fatal("核定前保存的抖音点赞数错误")
	}

	now = now.Add(25 * time.Hour)
	checkParticipant("兑奖", "待兑奖", 2)
	if s.Creative.Award(ctx, "operator", work, creative.AwardInput{Links: award.Links[:1]}) == nil {
		t.Fatal("漏核一个平台也发放了奖励")
	}

	must(s.Creative.Award(ctx, "operator", work, award))
	must(s.Creative.Award(ctx, "operator", work, award))
	earnings, err := s.Client.CreativeEarning.Query().All(ctx)
	must(err)
	for _, reward := range earnings {
		if reward.LikesReward && !reward.EligibleAt.Equal(time.Date(2026, 11, 3, 9, 55, 0, 0, time.UTC)) {
			t.Fatalf("点赞奖励未按核定日归期：%v", reward.EligibleAt)
		}
	}

	checkParticipant("结算", "待结算", 2)
	first++
	if s.Creative.SaveLikes(ctx, "operator", work, award.Links[0]) == nil {
		t.Fatal("保存操作覆盖了已核定的点赞数")
	}

	if s.Creative.Award(ctx, "operator", work, award) == nil {
		t.Fatal("已核定的点赞数被覆盖")
	}

	balance, err := s.Wallet(ctx, uid)
	must(err)
	if len(balance.PendingItems) != 2 || balance.PendingFen != "30600" || balance.AvailableFen != "0" {
		t.Fatalf("入账前资金错误 %+v", balance)
	}

	now = now.AddDate(0, 0, 7)
	s.LookupPost = func(_ context.Context, platform enum.Platform, _ string) (okdata.Post, error) {
		if platform == enum.PlatformXiaohongshu {
			return okdata.Post{}, okdata.ErrPostNotFound
		}

		return okdata.Post{ID: "work"}, nil
	}
	// A manual visibility check before the fee became payable had no settlement exception to open.
	_, err = s.Client.CreativeLink.Update().
		Where(creativelink.WorkIDEQ(work), creativelink.PlatformEQ(enum.PlatformXiaohongshu)).
		SetVisibility(enum.VisibilityUnavailable).
		SetGuestCheckedAt(now.Add(-time.Hour)).
		Save(ctx)
	must(err)
	must(s.CheckDueLinks(ctx, s.Day()))
	preview, err := s.PreviewSettlement(ctx, s.Day())
	must(err)
	if preview.AmountFen != "0" {
		t.Fatal("创作结算异常仍可入账", preview)
	}

	exception, err := s.Client.CreativeLink.Query().Where(creativelink.VisibilityEQ(enum.VisibilityUnavailable)).Only(ctx)
	must(err)
	appeal.LinkID = exception.ID
	remindAndCheck(enum.RemindException, "", "小红书作品链接当前不可见。如需申诉，请填写原因并上传平台违规或下架通知截图。")
	appeal.Revision = 3
	if err := s.Creative.SubmitAppeal(ctx, other.UserID, work, appeal); err == nil {
		t.Fatal("跨账号申诉成功")
	}

	must(s.Creative.SubmitAppeal(ctx, uid, work, appeal))
	must(s.Creative.SubmitAppeal(ctx, uid, work, appeal))
	rows, err := s.Creative.Appeals(ctx, uid, work)
	must(err)
	if len(rows) != 1 || rows[0].ReviewDueAt == nil {
		t.Fatal("申诉重复或未保留处理时限")
	}

	decision := submission.AppealDecision{Approve: true}
	must(s.Creative.DecideAppeal(ctx, "operator", rows[0].ID, decision))
	must(s.Creative.DecideAppeal(ctx, "operator", rows[0].ID, decision))
	now = now.AddDate(0, 0, 7)
	report, err := s.Month(ctx, "2026-11", settlement.MonthAccess{
		Pending: true,
		History: true,
	})
	must(err)
	for _, wk := range report.Weeks {
		if wk.ReviewToken != "" {
			input := settlement.SettlementInput{
				Key:         "credit-" + wk.Through,
				Through:     wk.Through,
				ReviewToken: wk.ReviewToken,
			}
			_, err = s.Settle(ctx, "operator", input)
			must(err)
			_, err = s.Settle(ctx, "operator", input)
			must(err)
		}
	}

	balance, err = s.Wallet(ctx, uid)
	must(err)
	checkParticipant("结算", "已结算", 2)
	roster, err = s.Creative.Participants(ctx, id)
	must(err)
	afterCredit := creative.ReminderInput{
		Kind:    enum.RemindCustom,
		Note:    "状态核对",
		Preview: in.Title + "：状态核对",
	}
	if roster.Rows[0].CanRemind || s.Creative.Remind(ctx, "operator", work, NewID(), afterCredit) == nil {
		t.Fatal("结算完成后仍可发起催办")
	}

	if balance.AvailableFen != "30600" || balance.PendingFen != "0" {
		t.Fatalf("入账后资金错误 %+v", balance)
	}
}

func TestCreativeQuotaFollowsSelectedAccount(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	login, err := s.DemoLogin(ctx, "creative-accounts")
	if err != nil {
		t.Fatal(err)
	}

	uid := login.UserID
	if err := s.PrepareTestUser(ctx, uid); err != nil {
		t.Fatal(err)
	}

	if err := s.Accounts.Bind(ctx, "operator", uid, accounts.BindInput{
		Platform: enum.PlatformDouyin,
		Value:    "other123",
	}); err != nil {
		t.Fatal(err)
	}

	catalog, err := s.Creative.Catalog(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, option := range catalog.AccountOptions {
		if option.Platform == enum.PlatformDouyin {
			ids = append(ids, option.ID)
		}
	}

	if len(ids) != 2 {
		t.Fatalf("可选择的抖音账号数量 %d", len(ids))
	}

	makeTask := func() string {
		t.Helper()
		id, err := s.Creative.Create(ctx, "operator", creative.TaskInput{
			Title:        "按号领取",
			ClaimLimit:   2,
			Requirements: "提交作品",
			CreationFen:  "100",
			MediaType:    enum.FilePNG,
			Platforms:    []enum.Platform{enum.PlatformDouyin},
			StartsAt:     s.Now().Add(-time.Hour),
			EndsAt:       s.Now().Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}

		return id
	}
	first, second := makeTask(), makeTask()
	claim := func(id, binding, key string) (string, error) {
		return s.Creative.ClaimAccounts(ctx, uid, id, key, map[enum.Platform]string{enum.PlatformDouyin: binding})
	}
	work, err := claim(first, ids[0], "first-account")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := claim(first, ids[1], "first-account"); err == nil {
		t.Fatal("同一幂等键不能更换账号")
	}

	if _, err := claim(second, ids[0], "second-account"); err == nil {
		t.Fatal("同一账号不能超过每日创作名额")
	}

	if secondWork, err := claim(first, ids[1], "second-account"); err != nil || secondWork == work {
		t.Fatal(err)
	}

	if err := s.Creative.Cancel(ctx, uid, work); err != nil {
		t.Fatal(err)
	}

	if _, err := claim(first, ids[0], "same-cancelled-account"); err == nil {
		t.Fatal("关闭重领时原账号仍能领取")
	}

	if _, err := claim(makeTask(), ids[0], "cancelled-account"); err != nil {
		t.Fatalf("放弃后应允许该账号领取其他创作任务：%v", err)
	}

	catalog, err = s.Creative.Catalog(ctx, uid)
	if err != nil || catalog.Used != 2 {
		t.Fatalf("创作名额应统计当前有效领取记录：%d，%v", catalog.Used, err)
	}
}

func TestStatisticsSeparatesClaimsOfTheSameCreativeTask(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	platforms := []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu}
	id, err := s.Creative.Create(ctx, "operator", creative.TaskInput{
		Title:        "同一创作任务",
		ClaimLimit:   2,
		Requirements: "提交作品",
		CreationFen:  "100",
		MediaType:    enum.FilePNG,
		Platforms:    platforms,
		StartsAt:     s.Now().Add(-time.Hour),
		EndsAt:       s.Now().Add(time.Hour),
	})
	must(err)
	for _, member := range []string{"stats-artist-one", "stats-artist-two"} {
		login, err := s.DemoLogin(ctx, member)
		must(err)
		must(s.PrepareTestUser(ctx, login.UserID))
		workID, err := s.Creative.Claim(ctx, login.UserID, id, "stats-claim")
		must(err)
		for _, platform := range platforms {
			must(s.Client.CreativeLink.Create().
				SetWorkID(workID).
				SetPlatform(platform).
				SetURL("https://example.org/" + workID + "/" + string(platform)).
				SetPublishedAt(s.Now()).
				Exec(ctx))
		}
	}

	report, err := s.StatisticsRange(ctx, s.Day(), s.Day(), settlement.StatisticsFilter{})
	must(err)
	if report.Metrics.Works != 2 || report.Metrics.Platforms != 4 || len(report.Publications) != 4 {
		t.Fatal("两人各领一次双平台任务，应有两条任务和四条明细", report.Metrics)
	}

	for i, row := range report.Publications {
		if row.Account == "" || row.Account == "—" {
			t.Fatal("应展示领取时的发布账号")
		}

		if i%2 == 0 {
			if row.RowSpan != 2 || len(row.Dates) != 1 || row.Dates[0] != s.Day() {
				t.Fatal("每次领取独立合并，同一天只显示一次", row)
			}
		} else if row.RowSpan != 0 {
			t.Fatal("第二个平台应归入同一次领取", row)
		}
	}
}
