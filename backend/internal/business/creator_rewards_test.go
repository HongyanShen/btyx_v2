package business

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/wallet"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/shopspring/decimal"
	"strings"
	"testing"
	"time"
)

func TestInvitationAndCreatorCreditsAreAtomic(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	host, err := s.DemoLogin(ctx, "inviter")
	if err != nil {
		t.Fatal(err)
	}

	friend, err := s.DemoLogin(ctx, "invited")
	if err != nil {
		t.Fatal(err)
	}

	r := rewards.Defaults()
	hostCode, err := s.Client.UserInviteCode.Get(ctx, host.UserID)
	if err != nil {
		t.Fatal(err)
	}

	if len(hostCode.Code) != 4 || !strings.ContainsAny(hostCode.Code, "0123456789") || hostCode.Code == strings.ToLower(hostCode.Code) || hostCode.Code == strings.ToUpper(hostCode.Code) {
		t.Fatalf("邀请码格式不正确 %q", hostCode.Code)
	}

	r.InviteFen = "20"
	r.FirstOrderFen = "100"
	if err := rewards.SavePolicy(ctx, s.Runtime, "operator", r); err != nil {
		t.Fatal(err)
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := rewards.Register(ctx, tx, friend.UserID, strings.ToLower(hostCode.Code), s.Now()); err != nil {
			return false, err
		}

		if err := rewards.Register(ctx, tx, friend.UserID, hostCode.Code, s.Now()); err != nil {
			return false, err
		}

		if err := rewards.Enroll(ctx, tx, friend.UserID, s.Now()); err != nil {
			return false, err
		}

		if err := rewards.Enroll(ctx, tx, friend.UserID, s.Now()); err != nil {
			return false, err
		}

		if err := tx.Wallet.Update().Where(wallet.UserIDEQ(friend.UserID)).SetAvailableFen(decimal.NewFromInt(2000)).Exec(ctx); err != nil {
			return false, err
		}

		for range 3 {
			if err := rewards.FirstOrder(ctx, tx, friend.UserID, s.Now()); err != nil {
				return false, err
			}
		}

		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	overview, err := rewards.Invitations(ctx, s.Client, host.UserID)
	if err != nil || overview.Code != "" || overview.Pending != "220" || overview.Total != "0" || overview.Enrolled != 1 || len(overview.Receipts) != 3 {
		t.Fatalf("邀请明细 %+v %v", overview, err)
	}

	if err := s.PrepareTestUser(ctx, host.UserID); err != nil {
		t.Fatal(err)
	}

	verified, err := rewards.Invitations(ctx, s.Client, host.UserID)
	if err != nil || verified.Code != hostCode.Code {
		t.Fatalf("实名后应可使用原邀请码: %s, %v", verified.Code, err)
	}

	if err := s.PrepareTestUser(ctx, friend.UserID); err != nil {
		t.Fatal(err)
	}

	file, err := s.Client.FileObject.Create().SetOwnerID("operator").SetName("test.mp4").SetBucket("test").SetObjectKey(NewID()).SetStatus(enum.FileReady).SetStorage(enum.FileStorageTOS).SetMediaType(enum.FileMP4).SetSize(9).Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	v, err := s.CreateTask(ctx, "operator", TaskInput{
		Title:     "月榜视频",
		Body:      "按要求发布",
		PriceFen:  "500",
		Files:     []string{file.ID},
		Platforms: []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu},
	})
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Claim(ctx, friend.UserID, v.TaskID, "monthly-test-claim")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Client.Assignment.UpdateOneID(a.ID).SetStatus(enum.AssignmentSettled).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	published := time.Date(2026, 10, 31, 14, 0, 0, 0, time.UTC)
	for i, p := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		old, err := s.Client.Submission.Query().Where(submission.AssignmentIDEQ(a.ID), submission.PlatformEQ(p)).Only(ctx)
		if ent.IsNotFound(err) {
			old, err = s.Client.Submission.Create().SetAssignmentID(a.ID).SetPlatform(p).SetWorkKey(NewID()).SetURL("https://example.org/test").Save(ctx)
		}

		if err != nil {
			t.Fatal(err)
		}

		if err := s.Client.Submission.UpdateOne(old).SetSettlementID("test-batch").SetStatus(enum.SubmissionApproved).SetPublishedAt(published.Add(time.Duration(i) * 24 * time.Hour)).SetObservedLikes(500).SetObservedComments(300).SetObservedFavorites(200).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}

	review, err := rewards.ReviewMonth(ctx, s.Client, "2026-10", s.Now())
	if err != nil || len(review.Candidates) != 1 || review.Candidates[0].ID != friend.UserID || review.Candidates[0].Completed != 1 {
		t.Fatalf("候选人 %+v %v", review, err)
	}

	ranks := map[string]int{friend.UserID: 1}
	for range 2 {
		if err := rewards.Publish(ctx, s.Runtime, "operator", "2026-10", review.Token, rewards.Places{
			Hot:     ranks,
			Volume:  ranks,
			Quality: ranks,
		}); err != nil {
			t.Fatal(err)
		}
	}

	balance, err := s.Wallet(ctx, friend.UserID)
	if err != nil || balance.AvailableFen != "2000" || balance.PendingFen != "35000" {
		t.Fatalf("重复发布或多榜入账错误 %+v %v", balance, err)
	}
}

func TestFirstOrderCreditsOnceAcrossPlatforms(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	host, err := s.DemoLogin(ctx, "platform-pays")
	if err != nil {
		t.Fatal(err)
	}

	friend, err := s.DemoLogin(ctx, "percentage-video")
	if err != nil {
		t.Fatal(err)
	}

	r := rewards.Defaults()
	r.FirstOrderFen = "123"
	if err := rewards.SavePolicy(ctx, s.Runtime, "operator", r); err != nil {
		t.Fatal(err)
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := rewards.Register(ctx, tx, friend.UserID, host.UserID, s.Now()); err != nil {
			return false, err
		}

		for range 2 {
			if err := rewards.FirstOrder(ctx, tx, friend.UserID, s.Now().AddDate(0, 0, -40)); err != nil {
				return false, err
			}
		}

		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	balance, err := s.Wallet(ctx, host.UserID)
	if err != nil || balance.AvailableFen != "0" || balance.PendingFen != "123" {
		t.Fatalf("入账前余额 %+v %v", balance, err)
	}

	for range 2 {
		if _, err := s.Settle(ctx, "operator", SettlementInput{
			Key:     "first-order-test",
			Through: s.Day(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	overview, err := rewards.Invitations(ctx, s.Client, host.UserID)
	if err != nil || overview.Total != "123" || overview.Pending != "0" || len(overview.Receipts) != 1 {
		t.Fatalf("入账后邀请明细 %+v %v", overview, err)
	}

	for _, statement := range []string{
		"UPDATE reward_earnings SET amount_fen=1 WHERE user_id=$1 AND batch_id<>''",
		"DELETE FROM reward_earnings WHERE user_id=$1 AND batch_id<>''",
	} {
		if _, err := s.DB.ExecContext(ctx, statement, host.UserID); err == nil {
			t.Fatal("已入账奖励明细必须保持不可变")
		}
	}
}
