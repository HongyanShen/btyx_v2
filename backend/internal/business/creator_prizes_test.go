package business

import (
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/ent/creatorfulfillment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
)

func TestOperatorSelectsCreatorAndFulfilsPhysicalPrizeOnce(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	friend, err := s.DemoLogin(ctx, "manual-prize")
	if err != nil {
		t.Fatal(err)
	}

	r := rewards.Defaults()
	r.HotPrizes[0] = incentive.Prize{
		Kind:     enum.PrizePhysical,
		Name:     "保温杯",
		Quantity: "2",
		Unit:     "个",
	}
	r.QualityPrizes[0] = incentive.Prize{
		Kind:      enum.PrizeCash,
		Name:      "创作奖金",
		AmountFen: "123",
		Unit:      "元",
	}
	if err := rewards.SavePolicy(ctx, s.Runtime, "operator", r); err != nil {
		t.Fatal(err)
	}

	review, err := rewards.ReviewMonth(ctx, s.Client, "2026-10", s.Now())
	if err != nil {
		t.Fatal(err)
	}

	ranks := map[string]int{friend.UserID: 1}
	for range 2 {
		if err := rewards.Publish(ctx, s.Runtime, "operator", "2026-10", review.Token, rewards.Places{
			Hot:     ranks,
			Quality: ranks,
		}); err != nil {
			t.Fatal(err)
		}
	}

	r.HotPrizes[0].Name = "下一期奖品"
	if err := rewards.SavePolicy(ctx, s.Runtime, "operator", r); err != nil {
		t.Fatal(err)
	}

	history, err := rewards.ReviewMonth(ctx, s.Client, "2026-10", s.Now())
	if err != nil || len(history.Board.Hot) != 1 || history.Board.Hot[0].Prize.Name != "保温杯" {
		t.Fatalf("已发布名次的奖励必须来自当时的快照: %+v %v", history.Board.Hot, err)
	}

	balance, err := s.Wallet(ctx, friend.UserID)
	if err != nil || balance.AvailableFen != "0" || balance.PendingFen != "123" {
		t.Fatalf("现金余额 %v %v", balance, err)
	}

	s.Now = func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }
	report, err := s.Month(ctx, "2026-11", settlement.MonthAccess{Pending: true})
	if err != nil {
		t.Fatal(err)
	}

	var period settlement.WeekDTO
	for _, week := range report.Weeks {
		if week.ReviewToken != "" {
			period = week
		}
	}

	if len(period.Lines) != 1 || !period.Lines[0].Reward || period.Lines[0].RewardKind != enum.LedgerCreatorReward || period.Lines[0].AmountFen != "123" {
		t.Fatalf("月榜奖励未进入运营核对明细 %+v", period)
	}

	for range 2 {
		if _, err := s.Settle(ctx, "operator", SettlementInput{
			Key:         "monthly-prize-credit",
			Through:     period.Through,
			ReviewToken: period.ReviewToken,
		}); err != nil {
			t.Fatal(err)
		}
	}

	balance, err = s.Wallet(ctx, friend.UserID)
	if err != nil || balance.AvailableFen != "123" || balance.PendingFen != "0" {
		t.Fatalf("月榜奖励确认入账 %v %v", balance, err)
	}

	row, err := s.Client.CreatorFulfillment.Query().Where(creatorfulfillment.UserIDEQ(friend.UserID)).Only(ctx)
	if err != nil || row.Prize.Name != "保温杯" || row.Prize.Quantity != "2" || row.FulfilledAt != nil {
		t.Fatalf("实物明细 %v %v", row, err)
	}

	for range 2 {
		if err := rewards.Fulfill(ctx, s.Runtime, "operator", "2026-10", row.ID); err != nil {
			t.Fatal(err)
		}
	}

	after, err := s.Client.CreatorFulfillment.Get(ctx, row.ID)
	if err != nil || after.FulfilledAt == nil || after.OperatorID != "operator" {
		t.Fatalf("发放状态 %v %v", after, err)
	}
}
