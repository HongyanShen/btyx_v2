package main

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"testing"
)

func TestCurrentDistributorAccountsExcludeRemovedSnapshot(t *testing.T) {
	var row distributorView
	row.PlatformAccounts = map[enum.Platform][]string{enum.PlatformDouyin: {"old", "remaining"}}
	row.setPlatformAccounts([]*ent.DistributionAccount{{
		ID:       "active",
		Handle:   "remaining",
		Platform: enum.PlatformDouyin,
	}, {
		ID:       "new",
		Handle:   "added",
		Platform: enum.PlatformDouyin,
	}}, nil)
	if len(row.AccountGroups[0].Rows) != 2 {
		t.Fatalf("expected only two current accounts: %+v", row.AccountGroups)
	}
}

func TestGroupShowsWorstLinkState(t *testing.T) {
	lines := []settlement.WeekLineDTO{{
		URL:        "a",
		Visibility: enum.VisibilityVisible,
	}, {
		URL:        "b",
		Visibility: enum.VisibilityUnknown,
	}}
	group := newSettlementGroup("member", nil, lines, "2026-12-11")
	if len(group.Checks) != 1 || group.Checks[0].Text != "待检测" {
		t.Fatalf("unknown: %+v", group.Checks)
	}

	lines = append(lines, settlement.WeekLineDTO{
		URL:        "c",
		Visibility: enum.VisibilityUnavailable,
	})
	group = newSettlementGroup("member", nil, lines, "2026-12-11")
	if len(group.Checks) != 1 || group.Checks[0].Text != "包含异常" {
		t.Fatalf("unavailable: %+v", group.Checks)
	}
}
