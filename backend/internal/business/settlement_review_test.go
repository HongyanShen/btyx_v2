package business

import (
	"baituber.cn/yanxuan/v2/ent/notification"
	"baituber.cn/yanxuan/v2/ent/rewardearning"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"context"
	"github.com/shopspring/decimal"
	"strings"
	"testing"
	"time"
)

func TestManualReviewCreditsAdjustsRejectsAndDefers(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	login, err := s.DemoLogin(ctx, "manual-settlement-review")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.PrepareTestUser(ctx, login.UserID); err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, reason := range []string{"补发甲", "补发乙", "补发丙"} {
		input := settlement.ManualEntry{
			UserID:    login.UserID,
			Through:   s.Day(),
			AmountFen: "10000",
			Reason:    reason,
			Key:       NewID(),
		}
		for range 2 {
			if err := s.AddManualEntry(ctx, "operator", input); err != nil {
				t.Fatal(err)
			}
		}

		row := s.Client.RewardEarning.Query().Where(rewardearning.ReasonEQ(reason)).OnlyX(ctx)
		ids = append(ids, row.ID)
	}

	invite := s.Client.RewardEarning.Create().
		SetUserID(login.UserID).
		SetReferenceID(NewID()).
		SetBusinessKey(NewID()).
		SetKind(enum.LedgerInviteReward).
		SetReason("好友报名通过").
		SetAmountFen(decimal.RequireFromString("100")).
		SetEligibleAt(now).
		SaveX(ctx)

	report, err := s.Month(ctx, "2026-12", settlement.MonthAccess{Pending: true})
	if err != nil {
		t.Fatal(err)
	}

	input := settlement.SettlementInput{
		Through: s.Day(),
		Key:     NewID(),
		Decisions: []settlement.LineDecision{
			{
				ID:        ids[0],
				AmountFen: "7500",
				Reason:    "补发差额",
			},
			{
				ID:     ids[1],
				Reject: true,
				Reason: "重复报送",
			},
			{
				ID:     invite.ID,
				Reject: true,
				Reason: "报名信息重复",
			},
		},
	}
	for _, week := range report.Weeks {
		if week.Through == s.Day() {
			input.ReviewToken = week.ReviewToken
		}
	}

	batch, err := s.Settle(ctx, "operator", input)
	if err != nil || batch.AmountFen != "7500" || batch.Count != 1 {
		t.Fatalf("credit: %+v %v", batch, err)
	}

	retry, err := s.Settle(ctx, "operator", input)
	if err != nil || retry.ID != batch.ID {
		t.Fatalf("retry: %+v %v", retry, err)
	}

	if s.Client.Wallet.Query().OnlyX(ctx).AvailableFen.String() != "7500" {
		t.Fatal("wallet mismatch")
	}

	rejected := s.Client.RewardEarning.GetX(ctx, ids[1])
	notices := s.Client.Notification.Query().Where(notification.UserIDEQ(login.UserID), notification.TitleEQ("结算入账未通过"))
	if count := notices.Clone().CountX(ctx); count != 2 {
		t.Fatalf("逐条拒绝通知数：%d，期望 2", count)
	}
	inviteNotice := notices.Clone().Where(notification.ReferenceIDEQ(invite.ID)).OnlyX(ctx)
	if !strings.Contains(inviteNotice.Body, "好友报名通过") || !strings.Contains(inviteNotice.Body, "报名信息重复") {
		t.Fatal(inviteNotice.Body)
	}
	notice := notices.Clone().Where(notification.ReferenceIDEQ(rejected.ID)).OnlyX(ctx)
	if notice.ReferenceID != rejected.ID || !strings.Contains(notice.Body, "重复报送") || !strings.Contains(notice.Body, "补发乙") || !strings.Contains(notice.Body, "客服") {
		t.Fatalf("拒绝补发通知不完整: %s", notice.Body)
	}
	deferred := s.Client.RewardEarning.GetX(ctx, ids[2])
	if rejected.SettlementRejection != "重复报送" || rejected.BatchID != "" || deferred.EligibleAt.Format(time.DateOnly) != "2026-12-18" {
		t.Fatalf("review disposition: %s %s", rejected.SettlementRejection, deferred.EligibleAt)
	}

	now = now.AddDate(0, 0, 7)
	preview, err := s.PreviewSettlement(ctx, s.Day())
	if err != nil || len(preview.Lines) != 1 || preview.Lines[0].SubmissionID != deferred.ID {
		t.Fatalf("next week: %+v %v", preview, err)
	}
}

func TestRejectingAllTaskEarningsNotifiesEachOwnerOnce(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	now := s.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	distributor, err := s.DemoLogin(ctx, "rejected-distribution")
	must(err)
	creator, err := s.DemoLogin(ctx, "rejected-creative")
	must(err)
	must(s.PrepareTestUser(ctx, distributor.UserID))
	must(s.PrepareTestUser(ctx, creator.UserID))

	version, err := s.CreateTask(ctx, "operator", TaskInput{
		Title: "分发稿", Body: "发布", PriceFen: "750", Platforms: []enum.Platform{enum.PlatformDouyin},
	})
	must(err)
	assigned, err := s.Claim(ctx, distributor.UserID, version.TaskID, NewID())
	must(err)
	link := s.Client.Submission.Create().
		SetAssignmentID(assigned.ID).
		SetPlatform(enum.PlatformDouyin).
		SetURL("https://v.douyin.com/settlement-notice/").
		SetWorkKey(NewID()).
		SetStatus(enum.SubmissionApproved).
		SetVisibility(enum.VisibilityManualVerified).
		SetGuestCheckedAt(now).
		SetEligibleDate(s.Day()).
		SaveX(ctx)

	taskID, err := s.Creative.Create(ctx, "operator", creative.TaskInput{
		Title: "创作稿", Project: "综艺", Requirements: "发布", MediaType: enum.FilePNG,
		CreationFen: "2000", PublishDays: 1, StartsAt: now.Add(-time.Hour),
		EndsAt: now.Add(time.Hour), RewardAt: now.Add(24 * time.Hour), Platforms: []enum.Platform{enum.PlatformDouyin},
	})
	must(err)
	work, err := s.Creative.Claim(ctx, creator.UserID, taskID, NewID())
	must(err)
	earning := s.Client.CreativeEarning.Create().
		SetWorkID(work).
		SetUserID(creator.UserID).
		SetLikesReward(false).
		SetAmountFen(decimal.RequireFromString("2000")).
		SetEligibleAt(now).
		SaveX(ctx)

	report, err := s.Month(ctx, s.Day()[:7], settlement.MonthAccess{Pending: true})
	must(err)
	input := settlement.SettlementInput{
		Through: s.Day(), Key: NewID(),
		Decisions: []settlement.LineDecision{
			{ID: link.ID, Reject: true, Reason: "作品不符合约定"},
			{ID: earning.ID, Reject: true, Reason: "创作稿重复"},
		},
	}
	for _, week := range report.Weeks {
		if week.Through == s.Day() {
			input.ReviewToken = week.ReviewToken
		}
	}
	for range 2 {
		batch, err := s.Settle(ctx, "operator", input)
		must(err)
		if batch.AmountFen != "0" {
			t.Fatal(batch.AmountFen)
		}
	}
	for _, expect := range []struct{ id, owner, reason string }{
		{link.ID, distributor.UserID, "作品不符合约定"},
		{earning.ID, creator.UserID, "创作稿重复"},
	} {
		n := s.Client.Notification.Query().Where(notification.ReferenceIDEQ(expect.id), notification.TitleEQ("结算入账未通过")).OnlyX(ctx)
		if n.UserID != expect.owner || !strings.Contains(n.Body, expect.reason) || !strings.Contains(n.Body, "联系客服") {
			t.Fatal(n.Body)
		}
	}
}
