package settlement

import (
	"archive/zip"
	"bytes"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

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
	data, err := ReportWorkbook(laborTable([]laborEntry{fee, next, reward}, "2026-11-23", "2026-11-29"))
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
		"AC1": "账期",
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

	data, err := ReportWorkbook(laborTable(fees, "2026-11-23", "2026-11-29"))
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
		"AH2": "20261123-20261129",
	} {
		value, err := book.GetCellValue(laborSheet, cell)
		if err != nil || value != want {
			t.Errorf("%s: got %q, want %q (%v)", cell, value, want, err)
		}
	}
}

func TestLaborExportWritesSelectedWeekForEveryPayee(t *testing.T) {
	first := laborEntry{
		member:  "member-a",
		name:    "甲",
		day:     "2026-12-10",
		work:    "work-a",
		links:   []laborPublication{{"2026-12-10", "https://example.com/work-a"}},
		kind:    "创作费",
		posting: "已入账",
		amount:  decimal.NewFromInt(125),
	}
	reward := first
	reward.kind = "点赞奖励"
	reward.posting = "待入账"
	second := laborEntry{
		member:  "member-b",
		name:    "乙",
		day:     "2026-12-12",
		work:    "work-b",
		links:   []laborPublication{{"2026-12-12", "https://example.com/work-b"}},
		kind:    "分发费",
		posting: "待入账",
		amount:  decimal.NewFromInt(250),
	}
	report := laborTable([]laborEntry{first, reward, second}, "2026-12-07", "2026-12-13")
	data, err := ReportWorkbook(report)
	if err != nil {
		t.Fatal(err)
	}

	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	defer book.Close()
	dimension, err := book.GetSheetDimension(laborSheet)
	if err != nil || dimension != "A1:AC4" {
		t.Fatalf("表格范围遗漏账期或合计行: %q (%v)", dimension, err)
	}

	for cell, want := range map[string]string{
		"AC1": "账期",
		"D2":  "甲",
		"AC2": "20261207-20261213",
		"AA2": "1",
		"AB2": "2.50",
		"G2":  first.day,
		"H2":  first.links[0].URL,
		"D3":  "乙",
		"AC3": "20261207-20261213",
		"AA3": "1",
		"AB3": "2.50",
		"S3":  second.day,
		"T3":  second.links[0].URL,
		"AB4": "5.00",
		"AC4": "",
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

func TestArtistWorkbookGroupsPlatformsAndUsesNickname(t *testing.T) {
	report := WeeklyReport{
		Title:   "数据统计",
		Headers: []string{"项目", "编号", "任务", "类型", "发布人", "平台", "形式", "日期", "链接"},
		Rows:    [][]string{{"测试", "A", "标题", "分发", "内部姓名", "抖音", "视频", "周一", "第一条"}, {"测试", "A", "标题", "分发", "内部姓名", "小红书", "视频", "周二", "第二条"}},
		Publications: []Publication{{
			RowSpan:  2,
			nickname: "公开昵称",
		}, {nickname: "公开昵称"}},
	}
	data, err := ReportWorkbook(report)
	if err != nil {
		t.Fatal(err)
	}

	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	defer book.Close()
	sheet := book.GetSheetName(0)
	ranges, err := book.GetMergeCells(sheet)
	if err != nil || len(ranges) != 6 {
		t.Fatalf("unexpected merged columns: %v %v", ranges, err)
	}

	for cell, want := range map[string]string{
		"E2": "公开昵称",
		"I2": "第一条",
		"I3": "第二条",
	} {
		got, err := book.GetCellValue(sheet, cell)
		if err != nil || got != want {
			t.Errorf("%s=%q, want %q (%v)", cell, got, want, err)
		}
	}
}

func TestPostedWorkbookWritesFullPhoneAsText(t *testing.T) {
	now := time.Now()
	week := WeekDTO{
		Through: "2026-12-07",
		Lines: []WeekLineDTO{{
			UserID:       "internal-member-id",
			AssignmentID: "work",
			AmountFen:    "375",
			CreditedAt:   &now,
		}},
	}
	data, err := Workbook(week, nil, map[string]string{"internal-member-id": "013800000001"})
	if err != nil {
		t.Fatal(err)
	}

	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()
	header, err := file.GetCellValue("入账明细", "B1")
	if err != nil || header != "手机号" {
		t.Fatalf("手机号列：%q, %v", header, err)
	}

	phone, err := file.GetCellValue("入账明细", "B2")
	if err != nil || phone != "013800000001" {
		t.Fatalf("文本手机号：%q, %v", phone, err)
	}
}
