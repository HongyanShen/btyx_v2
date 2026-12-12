package main

import (
	"slices"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
)

func TestSettlementGroupProjectLabels(t *testing.T) {
	lines := []settlement.WeekLineDTO{
		{Project: "说唱", AmountFen: "750"},
		{Project: "说唱", AmountFen: "750"},
		{Creative: true, Project: "创作任务 · 基础劳务费", ProjectName: "综艺", AmountFen: "2000"},
		{Reward: true, Project: "好友报名通过", RewardKind: enum.LedgerInviteReward, AmountFen: "100"},
		{Reward: true, Project: "人工补发", Title: "上期差额", RewardKind: enum.LedgerManualCredit, AmountFen: "0"},
	}
	group := newSettlementGroup("member", nil, lines, "2026-12-11")
	if !slices.Equal(group.Projects, []string{"分发任务 · 说唱", "创作任务 · 综艺", "好友报名通过", "人工补发 · 上期差额"}) {
		t.Fatal(group.Projects)
	}
	if strings.Contains(settlementCheckText(settlement.WeekLineDTO{Status: enum.SubmissionInvalid}), "重派") ||
		strings.Contains(settlementCheckText(settlement.WeekLineDTO{Status: enum.SubmissionInvalid}), "重新派发") {
		t.Fatal("仅凭失效状态不能判定重派")
	}
}
