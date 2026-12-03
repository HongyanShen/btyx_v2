package business

import (
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
	"context"
	"github.com/shopspring/decimal"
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
		if len(list.Rows) != 1 || list.Rows[0].Step != step || list.Rows[0].Status != status || len(list.Rows[0].Accounts) != accountCount {
			t.Fatalf("领取明细与履约进度不一致，预期 %s / %s / %d 个账号，实际 %+v", step, status, accountCount, list.Rows)
		}
	}
	checkParticipant("领取", "已领取", 0)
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
	must(s.Creative.Review(ctx, "operator", work, creative.ReviewInput{
		Revision: 1,
		Reason:   "补充话题",
	}))
	draft.Revision = 1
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

	must(s.Creative.Links(ctx, uid, work, links))
	must(s.Creative.Links(ctx, uid, work, links))
	checkParticipant("交链接", "已交链接", 2)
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

	now = now.Add(25 * time.Hour)
	checkParticipant("兑奖", "待兑奖", 2)
	if s.Creative.Award(ctx, "operator", work, creative.AwardInput{Links: award.Links[:1]}) == nil {
		t.Fatal("漏核一个平台也发放了奖励")
	}

	must(s.Creative.Award(ctx, "operator", work, award))
	must(s.Creative.Award(ctx, "operator", work, award))
	checkParticipant("结算", "待结算", 2)
	first++
	if s.Creative.Award(ctx, "operator", work, award) == nil {
		t.Fatal("已核定的点赞数被覆盖")
	}

	balance, err := s.Wallet(ctx, uid)
	must(err)
	if balance.PendingFen != "30600" || balance.AvailableFen != "0" {
		t.Fatalf("入账前资金错误 %+v", balance)
	}

	now = now.AddDate(0, 0, 7)
	s.LookupPost = func(_ context.Context, platform enum.Platform, _ string) (okdata.Post, error) {
		if platform == enum.PlatformXiaohongshu {
			return okdata.Post{}, okdata.ErrPostNotFound
		}

		return okdata.Post{ID: "work"}, nil
	}
	must(s.CheckDueLinks(ctx, s.Day()))
	preview, err := s.PreviewSettlement(ctx, s.Day())
	must(err)
	if preview.AmountFen != "0" {
		t.Fatal("创作结算异常仍可入账", preview)
	}

	exception, err := s.Client.CreativeLink.Query().Where(creativelink.VisibilityEQ(enum.VisibilityUnavailable)).Only(ctx)
	must(err)
	appeal.LinkID = exception.ID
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
	if balance.AvailableFen != "30600" || balance.PendingFen != "0" {
		t.Fatalf("入账后资金错误 %+v", balance)
	}
}
