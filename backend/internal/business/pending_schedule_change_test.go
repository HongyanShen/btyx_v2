package business

import (
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"github.com/shopspring/decimal"
)

func TestScheduleChangeReperiodsOnlyUncreditedRewards(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	allocated := time.Date(2026, 12, 7, 7, 28, 0, 0, time.UTC)
	old := allocated.AddDate(0, 0, 7)
	a, err := s.Client.Assignment.Create().SetCreatedAt(allocated).
		SetUserID("member").SetTaskID("task").SetVersionID("v1").SetPriceFen(decimal.NewFromInt(750)).
		SetSource(enum.SourceClaim).SetBusinessDate("2026-12-07").SetDueDate("2026-12-07").
		SetRequestKey("schedule-test").SetActorID("member").Save(ctx)
	must(err)
	link, err := s.Client.Submission.Create().SetAssignmentID(a.ID).SetPlatform(enum.PlatformDouyin).
		SetURL("https://v.douyin.com/sample/").SetWorkKey("work").SetStatus(enum.SubmissionApproved).
		SetVisibility(enum.VisibilityManualVerified).
		SetEligibleDate("2026-12-14").SetSettlementEligibleAt(old).Save(ctx)
	must(err)
	for _, batch := range []string{"", "credited"} {
		work, err := s.Client.CreativeWork.Create().SetTaskID("creative-task").SetUserID("member" + batch).
			SetRequestKey("creative" + batch).SetPublishFen(decimal.Zero).SetBusinessDate("2026-12-07").
			SetCreatedAt(allocated).Save(ctx)
		must(err)
		must(s.Client.CreativeEarning.Create().SetWorkID(work.ID).SetUserID("member" + batch).
			SetCreatedAt(allocated).SetLikesReward(false).SetAmountFen(decimal.NewFromInt(1500)).
			SetBatchID(batch).SetEligibleAt(old).Exec(ctx))
	}

	settings, err := s.DistributionSettings(ctx)
	must(err)
	settings.Schedule.SettlementFrequency = enum.SettlementDaily
	settings.Schedule.SettlementClock = "18:35"
	_, err = s.UpdateDistributionSettings(ctx, "operator", settings)
	must(err)
	want := time.Date(2026, 12, 7, 10, 35, 0, 0, time.UTC)
	link, err = s.Client.Submission.Get(ctx, link.ID)
	must(err)
	if link.EligibleDate != "2026-12-07" || !link.SettlementEligibleAt.Equal(want) {
		t.Errorf("distribution still opens on %s at %v", link.EligibleDate, link.SettlementEligibleAt)
	}

	for _, instant := range []time.Time{want.Add(-time.Second), want} {
		s.Now = func() time.Time { return instant }
		preview, err := s.PreviewSettlement(ctx, "2026-12-07")
		must(err)
		found := false
		for _, line := range preview.Lines {
			if line.SubmissionID == link.ID {
				found = true
			}
		}

		if found != instant.Equal(want) {
			t.Fatalf("at %v distribution visible in preview = %t", instant, found)
		}
	}

	changed, err := s.ReschedulePending(ctx, "18:35")
	must(err)
	if changed != 0 {
		t.Fatalf("unchanged schedule rewrote %d records", changed)
	}

	rows, err := s.Client.CreativeEarning.Query().All(ctx)
	must(err)
	for _, row := range rows {
		expected := want
		if row.BatchID != "" {
			expected = old
		}

		if !row.EligibleAt.Equal(expected) {
			t.Errorf("creative batch %q opens at %v, want %v", row.BatchID, row.EligibleAt, expected)
		}
	}
}
