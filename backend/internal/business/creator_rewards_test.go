package business

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/wallet"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/shopspring/decimal"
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
	r.InviteFen = "20"
	r.InviteePays = true
	if err := rewards.SavePolicy(ctx, s.Runtime, "operator", r); err != nil {
		t.Fatal(err)
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := rewards.Register(ctx, tx, friend.UserID, host.UserID); err != nil {
			return false, err
		}

		if err := rewards.Enroll(ctx, tx, friend.UserID); err != nil {
			return false, err
		}

		if err := rewards.Enroll(ctx, tx, friend.UserID); err != nil {
			return false, err
		}

		if err := tx.Wallet.Update().Where(wallet.UserIDEQ(friend.UserID)).SetAvailableFen(decimal.NewFromInt(2000)).Exec(ctx); err != nil {
			return false, err
		}

		for i, k := range []string{"work", "work", "second"} {
			fee, err := rewards.Commission(ctx, tx, friend.UserID, k, []string{"dy", "xhs", "extra"}[i], decimal.NewFromInt(500))
			if err != nil {
				return false, err
			}

			if (i == 0) != fee.Equal(decimal.NewFromInt(100)) {
				t.Fatalf("unexpected fee %v", fee)
			}
		}

		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	overview, err := rewards.Invitations(ctx, s.Client, host.UserID)
	if err != nil || overview.Total != "220" || overview.Enrolled != 1 || len(overview.Receipts) != 3 {
		t.Fatalf("邀请明细 %+v %v", overview, err)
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
	if err != nil || len(review.Candidates) != 1 || review.Candidates[0].Hits != 1 || review.Candidates[0].Completed != 1 {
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
	if err != nil || balance.AvailableFen != "36900" {
		t.Fatalf("重复发布或多榜入账错误 %+v %v", balance, err)
	}
}

func TestPlatformPercentageCommissionUsesCumulativeFen(t *testing.T) {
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
	r.Percent = true
	r.BasisPoints = 1000
	if err := rewards.SavePolicy(ctx, s.Runtime, "operator", r); err != nil {
		t.Fatal(err)
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if err := rewards.Register(ctx, tx, friend.UserID, host.UserID); err != nil {
			return false, err
		}

		for _, line := range []string{"dy", "xhs"} {
			fee, err := rewards.Commission(ctx, tx, friend.UserID, "video", line, decimal.NewFromInt(15))
			if err != nil {
				return false, err
			}

			if !fee.IsZero() {
				t.Fatal("平台承担时不应扣好友余额")
			}
		}

		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	overview, err := rewards.Invitations(ctx, s.Client, host.UserID)
	if err != nil || overview.Total != "3" || len(overview.Receipts) != 2 {
		t.Fatalf("两次各 15 分的结算按 10%% 合计奖励 3 分: %+v %v", overview, err)
	}
}
