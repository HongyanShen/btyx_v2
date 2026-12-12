package business

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/identitykey"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
	"crypto/sha256"
	"fmt"
	"github.com/shopspring/decimal"
	"strings"
	"testing"
	"time"
)

func TestSettlementDetailAfterMemberAbandonsReviewedTask(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	member, err := s.DemoLogin(ctx, "settlement-cancel-detail")
	must(err)
	must(s.PrepareTestUser(ctx, member.UserID))
	mode := enum.CancelBeforeScreenshot
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{DistributionCancel: &mode})
	must(err)
	version, err := s.CreateTask(ctx, "operator", TaskInput{
		Title:     "放弃结算验证",
		Body:      "发布",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	})
	must(err)
	work, err := s.Claim(ctx, member.UserID, version.TaskID, "detail-cancel-claim")
	must(err)
	must(okdatafixture.Submit(ctx, s.SubmissionService, member.UserID, work.ID, SubmitInput{
		Platform: enum.PlatformDouyin,
		URL:      "https://v.douyin.com/cancel-settlement/",
	}))
	must(s.ReviewAtRevision(ctx, "operator", work.ID, submission.ReviewInput{
		Platform: enum.PlatformDouyin,
		Revision: 1,
		Approved: true,
	}))
	original := s.Client.Submission.Query().OnlyX(ctx)
	must(s.CancelAssignment(ctx, member.UserID, work.ID))
	link := s.Client.Submission.Query().OnlyX(ctx)
	report, err := s.Month(ctx, link.EligibleDate[:7], settlement.MonthAccess{Pending: true})
	must(err)
	for _, week := range report.Weeks {
		if week.Through == link.EligibleDate {
			t.Fatal("只有已取消任务的周期仍出现在结算列表")
		}
	}

	if link.Status != enum.SubmissionInvalid || link.SettlementDeferred || link.EligibleDate == "" || link.EligibleDate != original.EligibleDate {
		t.Fatal("隐藏取消条目时改动了存档")
	}

	reward := s.Client.RewardEarning.Create().
		SetUserID(member.UserID).
		SetReferenceID(NewID()).
		SetBusinessKey(NewID()).
		SetKind(enum.LedgerInviteReward).
		SetReason("好友报名通过").
		SetAmountFen(decimal.RequireFromString("100")).
		SetEligibleAt(*link.SettlementEligibleAt).
		SaveX(ctx)

	report, err = s.Month(ctx, link.EligibleDate[:7], settlement.MonthAccess{Pending: true})
	must(err)
	for _, week := range report.Weeks {
		if week.Through == link.EligibleDate {
			if len(week.Lines) != 1 || week.Lines[0].ID != reward.ID {
				t.Fatal("混合周期应仅展示仍需结算的奖励")
			}

			return
		}
	}

	t.Fatal("同一期的正常奖励被隐藏")
}

func TestMemberCancelOwnerCheckAppealAndWeeklyReports(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	member, err := s.DemoLogin(ctx, "feedback-owner")
	must(err)
	other, err := s.DemoLogin(ctx, "feedback-other")
	must(err)
	uid := member.UserID
	must(s.PrepareTestUser(ctx, uid))
	input := TaskInput{
		Project:   "后会有期",
		Title:     "核对劳务费",
		Body:      "发布",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	}
	first, err := s.CreateTask(ctx, "operator", input)
	must(err)
	input.Project = "花海远去"
	second, err := s.CreateTask(ctx, "operator", input)
	must(err)
	if first.TaskCode != "HHYQ-F-001" || second.TaskCode != "HHYQ2-F-001" {
		t.Fatal(first.TaskCode, second.TaskCode)
	}

	limit := 1
	dailyLimit := 2
	mode := enum.CancelBeforeScreenshot
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{
		DailyLimit:         &dailyLimit,
		DistributionCancel: &mode,
		CancelLimit:        &limit,
	})
	must(err)
	work, err := s.Claim(ctx, uid, first.TaskID, "feedback-claim-first")
	must(err)
	must(s.CancelAssignment(ctx, uid, work.ID))
	must(s.CancelAssignment(ctx, uid, work.ID))
	if _, err := s.Claim(ctx, uid, first.TaskID, "feedback-reclaim-first"); err == nil {
		t.Fatal("同任务重领配置失效")
	}

	work, err = s.ClaimToday(ctx, uid, "feedback-claim-other")
	must(err)
	if work.TaskID != second.TaskID {
		t.Fatal("分发队列仍选择不可重领的任务")
	}

	inputPost := SubmitInput{
		Platform:   enum.PlatformDouyin,
		URL:        "https://v.douyin.com/verified-work/",
		Screenshot: "screenshot",
	}
	must(okdatafixture.Register(ctx, s.Accounts, other.UserID, inputPost.Platform, inputPost.URL))
	if err := s.Submit(ctx, uid, work.ID, inputPost); err == nil || !strings.Contains(err.Error(), "作品作者") {
		t.Fatal("其他分发员的链接未被驳回", err)
	}

	if err := s.Accounts.Bind(ctx, uid, uid, accounts.BindInput{
		Platform: enum.PlatformDouyin,
		Value:    other.UserID,
	}); err == nil {
		t.Fatal("其他人的账号可重复绑定")
	}

	if n, err := s.Client.Submission.Query().Count(ctx); err != nil || n != 0 {
		t.Fatal("错误链接已写入", err)
	}

	inputPost.URL = "https://v.douyin.com/feedback-own/"
	must(okdatafixture.Register(ctx, s.Accounts, uid, inputPost.Platform, inputPost.URL))
	must(s.Submit(ctx, uid, work.ID, inputPost))
	must(s.ReviewAtRevision(ctx, "operator", work.ID, submission.ReviewInput{
		Platform: enum.PlatformDouyin,
		Revision: 1,
		Approved: true,
	}))
	original, err := s.Client.Submission.Query().Only(ctx)
	must(err)
	plays := 12
	must(s.RecordPlayback(ctx, "operator", original.ID, settlement.PlaybackInput{
		Screenshot: "screenshot",
		Plays:      &plays,
	}))
	must(s.Client.PublicationMetricCall.Create().
		SetPublicationID(original.ID).
		SetCallKey("stats-review-fixture").
		SetLinkDigest(fmt.Sprintf("%x", sha256.Sum256([]byte(original.URL)))).
		SetViews(false).
		SetNoteID("").
		SetState(enum.MetricCallReview).
		Exec(ctx))
	stats, err := s.StatisticsReport(ctx, original.CreatedAt.In(time.FixedZone("Beijing", 8*3600)).Format(time.DateOnly), "花海远去")
	must(err)
	if len(stats.Publications) != 1 || !stats.Publications[0].EngagementReview || stats.Publications[0].PlaybackReview {
		t.Fatal("互动采集待核对标记应独立于播放量", stats.Publications)
	}

	if len(stats.Rows) != 1 || stats.Rows[0][12] != "12" {
		t.Fatal("按截图录入的播放量没有进入周报", stats.Rows)
	}

	must(s.Client.Submission.UpdateOne(original).SetVisibility(enum.VisibilityUnavailable).SetExceptionAt(s.Now()).SetGuestCheckedAt(s.Now()).Exec(ctx))
	file, err := s.Client.FileObject.Create().SetOwnerID(uid).SetName("report.png").SetMediaType(enum.FilePNG).SetSize(100).Save(ctx)
	must(err)
	appeal := submission.AppealInput{
		Explanation: "附平台后台截图",
		Files:       []string{file.ID},
	}
	if err := s.SubmitAppeal(ctx, other.UserID, original.ID, appeal); err == nil {
		t.Fatal("其他分发员可以申诉该任务")
	}

	must(s.SubmitAppeal(ctx, uid, original.ID, appeal))
	must(s.SubmitAppeal(ctx, uid, original.ID, appeal))
	rows, err := s.Appeals(ctx, uid, original.ID)
	must(err)
	if len(rows) != 1 {
		t.Fatal("重复申诉产生多条待审核记录")
	}

	before, err := s.LaborReport(ctx, original.EligibleDate, "花海", false)
	must(err)
	if before.Total != "0.00" {
		t.Fatal("限流申诉待审时进入劳务费")
	}

	must(s.ReviewAppeal(ctx, "operator", rows[0].ID, submission.AppealDecision{Reason: "请补证据"}))
	rows, err = s.Appeals(ctx, uid, original.ID)
	must(err)
	if rows[0].CanResubmit || s.SubmitAppeal(ctx, uid, original.ID, appeal) == nil {
		t.Fatal("未开放重复申诉")
	}

	allowRepeat := true
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{RepeatAppeal: &allowRepeat})
	must(err)
	rows, err = s.Appeals(ctx, uid, original.ID)
	must(err)
	if !rows[0].CanResubmit {
		t.Fatal("后台开放后未允许再次申诉")
	}

	must(s.SubmitAppeal(ctx, uid, original.ID, appeal))
	rows, err = s.Appeals(ctx, uid, original.ID)
	must(err)
	must(s.ReviewAppeal(ctx, "operator", rows[0].ID, submission.AppealDecision{Approve: true}))
	must(s.ReviewAppeal(ctx, "operator", rows[0].ID, submission.AppealDecision{Approve: true}))
	after, err := s.LaborReport(ctx, original.EligibleDate, "花海", false)
	must(err)
	if after.Total != "7.50" || len(after.Rows) != 1 || after.Rows[0][2] != second.TaskCode {
		t.Fatal("申诉通过后劳务费金额或编号错误", after.Total)
	}

	data, err := settlement.ReportWorkbook(after)
	must(err)
	must(s.CancelAssignment(ctx, uid, work.ID))
	cleared, err := s.Assignment(ctx, uid, work.ID)
	must(err)
	if cleared.Status != enum.AssignmentRevoked {
		t.Fatal("第二次取消已审核未结算任务未生效")
	}

	if len(data) < 1000 {
		t.Fatal("导出未包含有效工作簿")
	}
}

func TestIdentityReservationsPreventTwoOwners(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	reserve := func(uid string, verified bool) error {
		tx, err := s.Client.Tx(ctx)
		if err != nil {
			return err
		}

		defer tx.Rollback()
		if err := identitykey.Reserve(ctx, tx, s.Config.EncryptionKey, uid, "990000199001010017", verified); err != nil {
			return err
		}

		return tx.Commit()
	}
	results := make(chan error, 2)
	for _, uid := range []string{"one", "two"} {
		go func() { results <- reserve(uid, false) }()
	}

	a, b := <-results, <-results
	if (a == nil) == (b == nil) || a != nil && a != identitykey.ErrPending || b != nil && b != identitykey.ErrPending {
		t.Fatal(a, b)
	}

	row, err := s.Client.IdentityReservation.Query().Only(ctx)
	if err != nil || row.DocumentKey == "990000199001010017" {
		t.Fatal("没有唯一的脱敏预留记录", err)
	}

	if err := reserve(row.UserID, true); err != nil {
		t.Fatal(err)
	}

	if err := reserve("third", true); err != identitykey.ErrVerified {
		t.Fatal("已实名的身份证未被拦截", err)
	}

	if _, err := s.Client.User.Get(ctx, "third"); !ent.IsNotFound(err) {
		t.Fatal(err)
	}
}

func TestPublishingAccountQuotaAndProjectPrefix(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	member, err := s.DemoLogin(ctx, "multi-account")
	must(err)
	uid := member.UserID
	must(s.prepareEnrollment(ctx, uid))
	for _, handle := range []string{"first", "second"} {
		must(s.Accounts.Bind(ctx, "operator", uid, accounts.BindInput{
			Platform: enum.PlatformDouyin,
			Value:    handle,
		}))
	}

	must(s.Accounts.Bind(ctx, uid, uid, accounts.BindInput{
		Platform: enum.PlatformXiaohongshu,
		Value:    "third",
	}))
	list, err := s.Accounts.List(ctx, uid)
	must(err)
	if list.DailyLimit != 1 {
		t.Fatal("账号页应返回每号每日名额")
	}

	ids := map[string]string{}
	for _, row := range list.Accounts {
		ids[row.Handle] = row.ID
	}

	input := TaskInput{
		Project:   "选号验收",
		Title:     "平台发布",
		Body:      "按要求发布",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu},
	}
	// An old installation reserved a manual prefix for this project.
	must(s.Client.TaskNumberCounter.Create().SetName("project:" + input.Project).SetProjectPrefix("QC").SetLastNumber(0).Exec(ctx))
	first, err := s.CreateTask(ctx, "operator", input)
	must(err)

	second, err := s.CreateTask(ctx, "operator", input)
	must(err)
	if first.TaskCode != "XHYS-F-001" || second.TaskCode != "XHYS-F-002" {
		t.Fatal(first.TaskCode, second.TaskCode)
	}

	otherTask := input
	otherTask.Project = "QC"
	historical, err := s.CreateTask(ctx, "operator", otherTask)
	must(err)
	if historical.TaskCode != "QC2-F-001" {
		t.Fatal("历史编号前缀未保留", historical.TaskCode)
	}

	for _, name := range []string{"张三项目", "张三项目", "周四"} {
		saved, err := s.AddProject(ctx, "operator", name)
		must(err)
		if saved != name {
			t.Fatal(saved)
		}
	}

	for _, example := range []struct{ name, code string }{
		{"张三项目", "ZS-F-001"},
		{"周四", "ZS2-F-001"},
	} {
		otherTask.Project = example.name
		row, err := s.CreateTask(ctx, "operator", otherTask)
		must(err)
		if row.TaskCode != example.code {
			t.Fatalf("%s: %s", example.name, row.TaskCode)
		}
	}

	claim := func(key string, accounts map[enum.Platform]string) (task.AssignmentDTO, error) {
		return s.ClaimTodayAccounts(ctx, uid, key, task.ClaimInput{
			TaskID:   first.TaskID,
			Accounts: accounts,
		})
	}
	if _, err := claim("choose-required", nil); err == nil {
		t.Fatal("多账号未选仍可领取")
	}

	if _, err := claim("pending-choice", map[enum.Platform]string{
		enum.PlatformDouyin:      ids["first"],
		enum.PlatformXiaohongshu: ids["third"],
	}); err == nil {
		t.Fatal("待审核账号可领取")
	}

	if _, err := claim("first-choice", map[enum.Platform]string{enum.PlatformDouyin: ids["first"]}); err == nil {
		t.Fatal("双平台任务不能只用抖音号领取")
	}

	single := input
	single.Platforms = []enum.Platform{enum.PlatformDouyin}
	dy, err := s.CreateTask(ctx, "operator", single)
	must(err)
	work, err := s.AssignAccounts(ctx, "operator", uid, dy.TaskID, "dy-only", map[enum.Platform]string{enum.PlatformDouyin: ids["first"]})
	must(err)
	if len(work.Platforms) != 1 || work.PublishingHandles[enum.PlatformDouyin] != "first" {
		t.Fatal(work)
	}

	if _, err := claim("over-first-quota", map[enum.Platform]string{enum.PlatformDouyin: ids["first"]}); err == nil {
		t.Fatal("已用完的号可重复领取")
	}

	// A completed allocation still consumes its publishing account's daily allowance.
	must(s.Client.Assignment.UpdateOneID(work.ID).SetStatus(enum.AssignmentSettled).Exec(ctx))
	must(s.Accounts.Remove(ctx, "operator", uid, ids["first"]))
	must(s.Accounts.Bind(ctx, "operator", uid, accounts.BindInput{
		Platform: enum.PlatformDouyin,
		Value:    "first",
	}))
	rebound, err := s.Accounts.List(ctx, uid)
	must(err)
	for _, row := range rebound.Accounts {
		if row.Handle == "first" {
			if row.ID == ids["first"] || row.Remaining != 0 {
				t.Fatal("rebound publishing account regained quota", row)
			}

			ids["first"] = row.ID
		}
	}

	must(s.Accounts.Review(ctx, "operator", uid, ids["third"], true, ""))
	other, err := s.AssignAccounts(ctx, "operator", uid, second.TaskID, "manual-second", map[enum.Platform]string{
		enum.PlatformDouyin:      ids["second"],
		enum.PlatformXiaohongshu: ids["third"],
	})
	must(err)
	if len(other.Platforms) != 2 {
		t.Fatal(other.Platforms)
	}

	list, err = s.Accounts.List(ctx, uid)
	must(err)
	for _, row := range list.Accounts {
		if row.TodayUsed != 1 {
			t.Fatalf("%s used %d", row.Handle, row.TodayUsed)
		}
	}
}

func TestRejectedPublicationAppeal(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	login, err := s.DemoLogin(ctx, "rejected-link")
	must(err)
	uid := login.UserID
	must(s.PrepareTestUser(ctx, uid))
	v, err := s.CreateTask(ctx, "operator", TaskInput{
		Title:     "分发链接复核",
		Body:      "提交发布链接",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	})
	must(err)
	work, err := s.Claim(ctx, uid, v.TaskID, "reject-review-link")
	must(err)
	link := SubmitInput{
		Platform: enum.PlatformDouyin,
		URL:      "https://v.douyin.com/appeal-first/",
	}
	must(okdatafixture.Submit(ctx, s.SubmissionService, uid, work.ID, link))
	must(s.ReviewAtRevision(ctx, "operator", work.ID, submission.ReviewInput{
		Platform: link.Platform,
		Revision: 1,
		Reason:   "链接审核未通过",
	}))
	original, err := s.Client.Submission.Query().Only(ctx)
	must(err)
	file, err := s.Client.FileObject.Create().SetOwnerID(uid).SetName("appeal.png").SetMediaType(enum.FilePNG).SetSize(20).Save(ctx)
	must(err)
	days := 4
	_, err = s.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{AppealDays: &days})
	must(err)
	appeal := submission.AppealInput{Explanation: "平台下架通知",
		Files: []string{file.ID}}
	if err := s.SubmitAppeal(ctx, uid, original.ID, appeal); err == nil {
		t.Fatal("审核驳回仍可申诉")
	}

	must(s.Submit(ctx, uid, work.ID, link))
	must(s.ReviewAtRevision(ctx, "operator", work.ID, submission.ReviewInput{Platform: link.Platform,
		Revision: 2,
		Approved: true}))
	must(s.Client.Submission.UpdateOne(original).SetVisibility(enum.VisibilityUnavailable).SetExceptionAt(s.Now()).SetGuestCheckedAt(s.Now()).Exec(ctx))
	must(s.SubmitAppeal(ctx, uid, original.ID, appeal))
	rows, err := s.Appeals(ctx, uid, original.ID)
	must(err)
	if len(rows) != 1 || rows[0].ReviewDueAt == nil || rows[0].ReviewDueAt.Sub(s.Now().AddDate(0, 0, 4)).Abs() > time.Minute {
		t.Fatal("未采用四天的申诉处理期限")
	}

	must(s.ReviewAppeal(ctx, "operator", rows[0].ID, submission.AppealDecision{Approve: true}))
	original, err = s.Client.Submission.Get(ctx, original.ID)
	must(err)
	if original.Status != enum.SubmissionWaived || original.SettlementID != "" {
		t.Fatal("未恢复原链接结算资格，或提前入账")
	}
}
