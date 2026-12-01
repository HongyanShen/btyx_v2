package settlement

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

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
