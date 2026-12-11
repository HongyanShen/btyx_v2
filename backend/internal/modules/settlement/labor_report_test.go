package settlement

import (
	"github.com/shopspring/decimal"
	"testing"
	"time"
)

func TestLaborReportKeepsAwardAndFeeSeparateAcrossMonth(t *testing.T) {
	zone := time.FixedZone("Beijing", 8*3600)
	from, to, err := reportWeek("2026-12-01", time.Now().In(zone))
	if err != nil || from.Format(time.DateOnly) != "2026-11-30" || to.Format(time.DateOnly) != "2026-12-07" {
		t.Fatal(from, to, err)
	}

	entries := []laborEntry{
		{
			member: "one",
			code:   "HHYQ-001",
			kind:   "创作费",
			amount: decimal.RequireFromString("3000"),
		},
		{
			member: "one",
			code:   "HHYQ-001",
			kind:   "点赞奖励",
			amount: decimal.RequireFromString("500"),
		},
	}
	report := laborTable(entries, from.Format(time.DateOnly), to.AddDate(0, 0, -1).Format(time.DateOnly))
	if len(report.Rows) != 1 || report.Total != "35.00" || report.Rows[0][6] != "0.00" || report.Rows[0][7] != "30.00" || report.Rows[0][8] != "5.00" {
		t.Fatalf("错误的周劳务费汇总：%+v", report)
	}
}
