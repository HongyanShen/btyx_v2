package settlement

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

const laborSheet = "Sheet1"

type laborDay struct {
	date   string
	links  []string
	amount decimal.Decimal
}

type laborPayee struct {
	profile laborEntry
	artists []string
	days    map[string]*laborDay
	count   int
	total   decimal.Decimal
}

func (p *laborPayee) day(date string) *laborDay {
	if p.days[date] == nil {
		p.days[date] = &laborDay{date: date}
	}

	return p.days[date]
}

// A creative fee and its likes reward can cover the same published work.
func laborPayees(fees []laborEntry) ([]laborPayee, map[string]int, string) {
	groups := make(map[string][]laborEntry)
	var members []string
	for _, fee := range fees {
		if _, ok := groups[fee.member]; !ok {
			members = append(members, fee.member)
		}

		groups[fee.member] = append(groups[fee.member], fee)
	}

	widths := make(map[string]int)
	var payees []laborPayee
	var unitPrice string
	uniform := true
	for _, member := range members {
		entries := groups[member]
		listed := make(map[[2]string]bool)
		payee := laborPayee{
			profile: entries[0],
			days:    make(map[string]*laborDay),
		}
		for _, entry := range entries {
			if entry.project != "" && !slices.Contains(payee.artists, entry.project) {
				payee.artists = append(payee.artists, entry.project)
			}

			day := payee.day(entry.day)
			day.amount = day.amount.Add(entry.amount)
			payee.total = payee.total.Add(entry.amount)
			widths[day.date] = max(1, widths[day.date])
			price := entry.amount.Shift(-2).String()
			if unitPrice == "" {
				unitPrice = price
			}

			if entry.kind != "分发费" || len(entry.links) != 1 || price != unitPrice {
				uniform = false
			}

			for _, link := range entry.links {
				workLink := [2]string{entry.work, link.URL}
				if listed[workLink] || link.URL == "" {
					uniform = false
					continue
				}

				listed[workLink] = true
				published := payee.day(link.Day)
				published.links = append(published.links, link.URL)
				widths[link.Day] = max(widths[link.Day], len(published.links))
				payee.count++
			}
		}

		payees = append(payees, payee)
	}

	countHeader := "总条数"
	if uniform && unitPrice != "" {
		countHeader += "\n（单条" + unitPrice + "元）"
	}

	return payees, widths, countHeader
}

type laborColumn struct {
	title string
	width float64
	style int
}

type laborDateColumns struct {
	date  string
	first int // 1-based time column
	links int
}

func laborWorkbook(report WeeklyReport) ([]byte, error) {
	book := excelize.NewFile()
	defer book.Close()

	payees, widths, countHeader := laborPayees(report.laborEntries)
	dates := slices.Sorted(maps.Keys(widths))
	columns := []laborColumn{
		{"项目", 14.125, 0}, {"艺人", 9, 0}, {"编号", 15, 0},
		{"姓名", 9, 0}, {"身份证号", 22, 0}, {"电话号码", 18, 0},
	}
	var blocks []laborDateColumns
	// The supplied finance form reserves ten, two and two link cells.
	// Grow each date independently when the selected week has more works.
	for index := range max(3, len(dates)) {
		block := laborDateColumns{
			first: len(columns) + 1,
			links: 2,
		}
		if index == 0 {
			block.links = 10
		}

		if index < len(dates) {
			block.date = dates[index]
			block.links = max(block.links, widths[block.date])
		}

		if len(columns)+block.links+5 > excelize.MaxColumns {
			return nil, fmt.Errorf("劳务报表超过 Excel 最大列数")
		}

		style := 1 + index%3
		columns = append(columns, laborColumn{"时间", 13, style})
		for link := range block.links {
			title := ""
			if link == 0 {
				title = "链接"
			}

			columns = append(columns, laborColumn{title, 12, style})
		}

		columns = append(columns, laborColumn{"金额", 12, style})
		blocks = append(blocks, block)
	}

	columns = append(columns, laborColumn{countHeader, 18, 4}, laborColumn{"本周总金额", 15, 4})
	totalColumn := len(columns)
	columns = append(columns, laborColumn{"账期", 22, 4})
	if err := laborSheetHeader(book, columns, blocks); err != nil {
		return nil, err
	}

	style := excelize.Style{
		Font: &excelize.Font{
			Family: "宋体",
			Size:   10,
		},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
			WrapText:   true,
		},
	}
	bodyStyle, err := book.NewStyle(&style)
	if err != nil {
		return nil, err
	}

	style.NumFmt = 2
	moneyStyle, err := book.NewStyle(&style)
	if err != nil {
		return nil, err
	}

	dateFormat := "yyyy-mm-dd"
	style.NumFmt = 0
	style.CustomNumFmt = &dateFormat
	dateStyle, err := book.NewStyle(&style)
	if err != nil {
		return nil, err
	}

	period := strings.ReplaceAll(report.Start, "-", "") + "-" + strings.ReplaceAll(report.End, "-", "")
	for index, payee := range payees {
		row := index + 2
		if err := book.SetCellStyle(laborSheet, laborCell(1, row), laborCell(len(columns), row), bodyStyle); err != nil {
			return nil, err
		}

		if err := writeLaborPayee(book, row, payee, blocks, totalColumn, moneyStyle, dateStyle); err != nil {
			return nil, err
		}

		if err := book.SetCellStr(laborSheet, laborCell(totalColumn+1, row), period); err != nil {
			return nil, err
		}
	}

	if err := writeLaborMoney(book, laborCell(totalColumn, len(payees)+2), report.Total, moneyStyle); err != nil {
		return nil, err
	}

	if err := book.SetSheetDimension(laborSheet, "A1:"+laborCell(len(columns), len(payees)+2)); err != nil {
		return nil, err
	}

	buffer, err := book.WriteToBuffer()
	if err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

func laborSheetHeader(book *excelize.File, columns []laborColumn, blocks []laborDateColumns) error {
	var styles []int
	for _, color := range []string{"E3F2D9", "FCF2CE", "75BD42", "FFFF00", ""} {
		style := excelize.Style{
			Font: &excelize.Font{
				Family: "宋体",
				Size:   10,
				Bold:   color == "",
			},
			Alignment: &excelize.Alignment{
				Horizontal: "center",
				Vertical:   "center",
				WrapText:   true,
			},
		}
		if color != "" {
			style.Fill = excelize.Fill{
				Type:    "pattern",
				Pattern: 1,
				Color:   []string{color},
			}
		}

		id, err := book.NewStyle(&style)
		if err != nil {
			return err
		}

		styles = append(styles, id)
	}

	for index, column := range columns {
		name, err := excelize.ColumnNumberToName(index + 1)
		if err != nil {
			return err
		}

		cell := name + "1"
		if err := book.SetColWidth(laborSheet, name, name, column.width); err != nil {
			return err
		}

		if err := book.SetCellStr(laborSheet, cell, column.title); err != nil {
			return err
		}

		if err := book.SetCellStyle(laborSheet, cell, cell, styles[column.style]); err != nil {
			return err
		}
	}

	for index, block := range blocks {
		span := block.links
		if index == 0 {
			span = 4 // H1:K1 in the finance template
		}

		if err := book.MergeCell(laborSheet, laborCell(block.first+1, 1), laborCell(block.first+span, 1)); err != nil {
			return err
		}
	}

	return book.SetRowHeight(laborSheet, 1, 31)
}

func writeLaborPayee(book *excelize.File, row int, payee laborPayee, blocks []laborDateColumns, last, moneyStyle, dateStyle int) error {
	profile := payee.profile
	values := []string{"白兔严选 · 营销分发", strings.Join(payee.artists, "、"), "", profile.name, profile.document, profile.phone}
	if err := book.SetSheetRow(laborSheet, laborCell(1, row), &values); err != nil {
		return err
	}

	if err := book.SetCellInt(laborSheet, laborCell(3, row), int64(row-1)); err != nil {
		return err
	}

	if err := book.SetRowHeight(laborSheet, row, 63); err != nil {
		return err
	}

	for _, block := range blocks {
		day := payee.days[block.date]
		if day == nil {
			continue
		}

		date, err := time.Parse(time.DateOnly, day.date)
		if err != nil {
			return err
		}

		cell := laborCell(block.first, row)
		if err := book.SetCellValue(laborSheet, cell, date); err != nil {
			return err
		}

		if err := book.SetCellStyle(laborSheet, cell, cell, dateStyle); err != nil {
			return err
		}

		for index, link := range day.links {
			cell := laborCell(block.first+1+index, row)
			if err := book.SetCellStr(laborSheet, cell, link); err != nil {
				return err
			}

			if err := book.SetCellHyperLink(laborSheet, cell, link, "External"); err != nil {
				return err
			}
		}

		cell = laborCell(block.first+block.links+1, row)
		if err := writeLaborMoney(book, cell, day.amount.Shift(-2).StringFixed(2), moneyStyle); err != nil {
			return err
		}
	}

	if err := book.SetCellInt(laborSheet, laborCell(last-1, row), int64(payee.count)); err != nil {
		return err
	}

	return writeLaborMoney(book, laborCell(last, row), payee.total.Shift(-2).StringFixed(2), moneyStyle)
}

func writeLaborMoney(book *excelize.File, cell, amount string, style int) error {
	if err := book.SetCellDefault(laborSheet, cell, amount); err != nil {
		return err
	}

	return book.SetCellStyle(laborSheet, cell, cell, style)
}

func laborCell(column, row int) string {
	name, _ := excelize.ColumnNumberToName(column)
	return name + strconv.Itoa(row)
}
