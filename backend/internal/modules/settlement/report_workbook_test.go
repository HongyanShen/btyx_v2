package settlement

import (
	"archive/zip"
	"bytes"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestLaborExportMatchesFinanceTemplate(t *testing.T) {
	fee := laborEntry{
		member:   "member",
		project:  "测试艺人",
		code:     "XM-001",
		work:     "work1",
		document: "001234567890123456",
		phone:    "013800000000",
		day:      "2026-11-23",
		links:    []laborPublication{{"2026-11-23", "https://example.com/one"}},
		kind:     "分发费",
		amount:   decimal.RequireFromString("750"),
	}
	next := fee
	next.work = "work2"
	next.code = "XM-002"
	next.day = "2026-11-25"
	next.links = []laborPublication{
		{next.day, "https://example.com/two"},
		{"2026-11-26", "https://example.com/three"},
	}
	next.kind = "创作费"
	next.amount = decimal.RequireFromString("3000")
	reward := next
	reward.kind = "点赞奖励"
	reward.amount = decimal.RequireFromString("125")
	data, err := ReportWorkbook(laborTable([]laborEntry{fee, next, reward}))
	if err != nil {
		t.Fatal(err)
	}

	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	defer book.Close()

	sheet := book.GetSheetName(0)
	for cell, want := range map[string]string{
		"A1":  "项目",
		"B1":  "艺人",
		"C1":  "编号",
		"F1":  "电话号码",
		"G1":  "时间",
		"H1":  "链接",
		"R1":  "金额",
		"S1":  "时间",
		"T1":  "链接",
		"V1":  "金额",
		"W1":  "时间",
		"X1":  "链接",
		"Z1":  "金额",
		"AA1": "总条数",
		"AB1": "本周总金额",
		"B2":  fee.project,
		"C2":  "1",
		"E2":  fee.document,
		"F2":  fee.phone,
		"G2":  fee.day,
		"S2":  next.day,
		"W2":  "2026-11-26",
		"R2":  "7.50",
		"V2":  "31.25",
		"AA2": "3",
		"AB2": "38.75",
		"AB3": "38.75",
	} {
		got, err := book.GetCellValue(sheet, cell)
		if err != nil || got != want {
			t.Errorf("%s: got %q, want %q (%v)", cell, got, want, err)
		}
	}

	for cell, want := range map[string]string{
		"H2": fee.links[0].URL,
		"T2": "https://example.com/two",
		"X2": "https://example.com/three",
	} {
		ok, target, err := book.GetCellHyperLink(sheet, cell)
		if err != nil || !ok || target != want {
			t.Errorf("link %s: %q (%v)", cell, target, err)
		}
	}

	merges, err := book.GetMergeCells(sheet)
	if err != nil || len(merges) != 3 || merges[0].GetStartAxis() != "H1" || merges[0].GetEndAxis() != "K1" {
		t.Fatalf("unexpected template header merges: %v (%v)", merges, err)
	}
}

func TestLaborExportExtendsDateAndLinkColumns(t *testing.T) {
	var fees []laborEntry
	for index := range 14 {
		day := "2026-11-23"
		if index >= 11 {
			day = "2026-11-" + strconv.Itoa(index+13)
		}

		work := strconv.Itoa(index)
		fees = append(fees, laborEntry{
			member: "one",
			work:   work,
			day:    day,
			links:  []laborPublication{{day, "https://example.com/" + work}},
			amount: decimal.RequireFromString("750"),
			kind:   "分发费",
		})
	}

	data, err := ReportWorkbook(laborTable(fees))
	if err != nil {
		t.Fatal(err)
	}

	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	defer book.Close()
	for cell, want := range map[string]string{
		"R2":  "https://example.com/10",
		"S2":  "82.50",
		"AB2": "2026-11-26",
		"AC2": "https://example.com/13",
		"AF1": "总条数\n（单条7.5元）",
		"AF2": "14",
		"AG3": "105.00",
	} {
		value, err := book.GetCellValue(laborSheet, cell)
		if err != nil || value != want {
			t.Errorf("%s: got %q, want %q (%v)", cell, value, want, err)
		}
	}
}

func TestLaborWorkbookUsesNumericAmountsAndTextIdentifiers(t *testing.T) {
	report := WeeklyReport{
		Title:   "劳务报表",
		Headers: []string{"身份证号", "金额（元）1", "任务条数"},
		Rows:    [][]string{{"001234567890123456", "7.50", "1"}},
		Total:   "7.50",
	}
	data, err := ReportWorkbook(report)
	if err != nil {
		t.Fatal(err)
	}

	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}

	f, err := z.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(string(raw), "<v>7.50</v>") != 2 || !strings.Contains(string(raw), "<v>1</v>") || !strings.Contains(string(raw), ">001234567890123456</t>") {
		t.Fatal("请保留证件文本，金额和笔数应能在 Excel 中直接求和")
	}
}
