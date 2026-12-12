package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"github.com/shopspring/decimal"
)

func newSettlementWeek(week settlement.WeekDTO, today string, users map[string]*identity.UserDTO, canCredit, canExport bool) settlementWeek {
	view := settlementWeek{
		WeekDTO: week,
		Date:    settlementShortDate(week.Through),
		Due:     week.Due,
		Label:   settlementWeekName(week, today),
	}
	qualified := settlementQualified(week.Lines)
	view.Amount = settlementYuan(settlementAmount(qualified))
	view.People = settlementPeople(qualified)
	view.Projects = strings.Join(settlementProjectTotals(qualified), " · ")
	pending := settlementPending(qualified)
	ready := settlementReady(pending)
	var next *time.Time
	for _, line := range pending {
		if !line.Due && line.EligibleAt != nil && (next == nil || line.EligibleAt.Before(*next)) {
			next = line.EligibleAt
		}
	}

	if next != nil {
		view.NextCredit = next.In(beijing).Format("15:04")
	}

	paid := slices.ContainsFunc(week.Lines, func(line settlement.WeekLineDTO) bool { return line.CreditedAt != nil })
	view.Export = paid && canExport
	if len(ready) > 0 {
		view.Badge, view.Tone = "待核对", "waiting"
		if canCredit {
			view.Credit = fmt.Sprintf("核对无误，确认入账（%d 人 · %s）", settlementPeople(ready), settlementYuan(settlementAmount(ready)))
		}
	} else if len(pending) == 0 && paid {
		view.Badge, view.Tone = "已入账", "success"
	} else if len(pending) > 0 || !view.Due {
		view.Badge, view.Tone = "还没到结算日", "neutral"
		if strings.HasPrefix(view.Label, "本周") {
			view.Badge = "本周进行中"
		}
	}

	groups := make(map[string][]settlement.WeekLineDTO)
	var order []string
	for _, line := range week.Lines {
		if _, exists := groups[line.UserID]; !exists {
			order = append(order, line.UserID)
		}

		groups[line.UserID] = append(groups[line.UserID], line)
	}

	var waiting []string
	for _, id := range order {
		group := newSettlementGroup(id, users[id], groups[id], week.Start)
		view.Groups = append(view.Groups, group)
		if group.Waiting > 0 {
			view.Waiting++
			waiting = append(waiting, fmt.Sprintf("%s %d 条", group.Name, group.Waiting))
		} else if slices.ContainsFunc(group.lines, func(line settlement.WeekLineDTO) bool { return line.HasScreenshot }) {
			view.Done++
		}
	}

	view.WaitingLabel = strings.Join(waiting, "、")
	return view
}

func newSettlementGroup(id string, owner *identity.UserDTO, lines []settlement.WeekLineDTO, start string) settlementGroup {
	qualified := settlementQualified(lines)
	group := settlementGroup{
		ID:          id,
		Owner:       owner,
		Name:        "分发员",
		Qualified:   settlementTaskCount(qualified),
		Prices:      settlementPrices(qualified),
		Amount:      settlementYuan(settlementAmount(qualified)),
		NeedsCredit: len(settlementPending(qualified)) > 0,
		Ready:       len(settlementReady(qualified)) > 0,
		lines:       lines,
	}
	if owner != nil {
		group.Name = creatorIdentity(*owner)
	}

	wait := make(map[string]bool)
	late := make(map[string]bool)
	var last *settlement.WeekLineDTO
	for i := range lines {
		line := &lines[i]
		if settlementWaiting(*line) {
			wait[line.AssignmentID] = true
		}

		if line.TaskDate < start && line.AmountFen != "0" {
			late[line.AssignmentID] = true
		}

		if line.AmountFen != "0" && line.CreditedAt != nil && (last == nil || line.CreditedAt.After(*last.CreditedAt)) {
			last = line
		}

	}

	group.Waiting, group.Late = len(wait), len(late)
	for _, line := range lines {
		project := settlementProjectLabel(line)
		if !slices.Contains(group.Projects, project) {
			group.Projects = append(group.Projects, project)
		}
	}
	group.Checks = settlementLinkSummary(lines)

	if last != nil {
		group.Posted = last.CreditedAt.In(beijing).Format("1/2 15:04")
		if last.CreditedBy != "" {
			group.Posted += " · " + last.CreditedBy
		}
	}

	return group
}

func (admin *admin) loadSettlementDetail(ctx context.Context, week settlementWeek, group settlementGroup) (*settlementDetail, error) {
	detail := &settlementDetail{
		Title:   group.Name + " · " + week.Label + " 结算明细",
		Amount:  group.Amount,
		Waiting: group.Amount == "¥0.00" && group.Waiting > 0,
	}

	for _, line := range group.lines {
		amount, _ := decimal.NewFromString(line.AmountFen)
		detail.Rows = append(detail.Rows, settlementDetailRow{
			WeekLineDTO:  line,
			Date:         settlementShortDate(line.PublishedOn),
			PlatformName: platformNames[line.Platform],
			Amount:       settlementYuan(amount),
			Waiting:      settlementWaiting(line),
			Check: settlementCheck{
				Text:   settlementCheckText(line),
				Danger: line.Visibility == enum.VisibilityUnavailable,
			},
		})
	}

	return detail, nil
}

func settlementLinkSummary(lines []settlement.WeekLineDTO) []settlementCheck {
	var count int
	pending := false
	for _, line := range lines {
		links := line.Links
		if len(links) == 0 && line.URL != "" {
			links = []settlement.LinkCheck{{Visibility: line.Visibility}}
		}

		for _, link := range links {
			count++
			switch link.Visibility {
			case enum.VisibilityUnavailable:
				return []settlementCheck{{
					Text:   "包含异常",
					Danger: true,
				}}
			case enum.VisibilityVisible, enum.VisibilityManualVerified:
			default:
				pending = true
			}
		}
	}

	if pending {
		return []settlementCheck{{Text: "待检测"}}
	}

	if count > 0 {
		return []settlementCheck{{Text: "正常"}}
	}

	return nil
}

func settlementShortDate(value string) string {
	date, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return "—"
	}

	return date.Format("1/2")
}

func settlementWeekName(week settlement.WeekDTO, today string) string {
	if week.Start == week.End {
		return settlementShortDate(week.Start)
	}

	name := settlementShortDate(week.Start) + "–" + settlementShortDate(week.End)
	if !week.Weekly {
		return name
	}

	if today >= week.Start && today <= week.End {
		return "本周 " + name
	}

	through, _ := time.Parse(time.DateOnly, week.Through)
	current, _ := time.Parse(time.DateOnly, today)
	if today >= week.Through && current.Before(through.AddDate(0, 0, 7)) {
		return "上周 " + name
	}

	return name
}

func settlementWaiting(line settlement.WeekLineDTO) bool {
	return !line.Reward && !line.Creative && !line.HasScreenshot && line.Status != enum.SubmissionInvalid
}

func settlementCheckText(line settlement.WeekLineDTO) string {
	if line.Reward {
		return "现金奖励"
	}

	if line.Exception {
		switch line.AppealStatus {
		case enum.AppealPending:
			return "作品不可见 · 申诉中"
		case enum.AppealApproved:
			return "申诉通过 · 照常结算"
		case enum.AppealRejected:
			return "申诉未通过 · 不予结算"
		default:
			return "作品不可见 · 结算异常，尚未申诉"
		}
	}

	if line.Visibility == enum.VisibilityUnknown {
		return "作品可见性待核实"
	}

	if line.Creative {
		return line.Project
	}

	if line.Status == enum.SubmissionInvalid {
		return label(line.InvalidReason, "平台记录已失效") + "，这条不结算"
	}

	if line.Status == enum.SubmissionWaived {
		return "素材问题，照常结算"
	}

	switch line.Visibility {
	case enum.VisibilityVisible:
		return "✓ 作品可见"
	case enum.VisibilityManualVerified:
		return "✓ 已人工确认可见"
	case enum.VisibilityUnavailable:
		return "✕ 作品不可见，不结算"
	default:
		return "待确认链接可见"
	}
}

func settlementQualifies(line settlement.WeekLineDTO) bool {
	return line.AmountFen != "0"
}

func settlementQualified(lines []settlement.WeekLineDTO) []settlement.WeekLineDTO {
	var result []settlement.WeekLineDTO
	for _, line := range lines {
		if settlementQualifies(line) {
			result = append(result, line)
		}
	}

	return result
}

func settlementPending(lines []settlement.WeekLineDTO) []settlement.WeekLineDTO {
	var result []settlement.WeekLineDTO
	for _, line := range lines {
		if settlementQualifies(line) && line.CreditedAt == nil {
			result = append(result, line)
		}
	}

	return result
}

func settlementReady(lines []settlement.WeekLineDTO) []settlement.WeekLineDTO {
	var result []settlement.WeekLineDTO
	for _, line := range lines {
		if line.Due && settlementQualifies(line) && line.CreditedAt == nil {
			result = append(result, line)
		}
	}

	return result
}

func settlementAmount(lines []settlement.WeekLineDTO) decimal.Decimal {
	amount := decimal.Zero
	for _, line := range lines {
		value, _ := decimal.NewFromString(line.AmountFen)
		amount = amount.Add(value)
	}

	return amount
}

func settlementPeople(lines []settlement.WeekLineDTO) int {
	people := make(map[string]bool)
	for _, line := range lines {
		people[line.UserID] = true
	}

	return len(people)
}

func settlementTaskCount(lines []settlement.WeekLineDTO) int {
	tasks := make(map[string]bool)
	for _, line := range lines {
		tasks[line.AssignmentID] = true
	}

	return len(tasks)
}

func settlementProjectTotals(lines []settlement.WeekLineDTO) []string {
	projects := make(map[string]decimal.Decimal)
	var order []string
	for _, line := range lines {
		project := label(line.Project, "未指定项目")
		if _, exists := projects[project]; !exists {
			order = append(order, project)
		}

		price, _ := decimal.NewFromString(line.AmountFen)
		projects[project] = projects[project].Add(price)
	}

	result := make([]string, 0, len(order))
	for _, project := range order {
		result = append(result, project+" "+settlementYuan(projects[project]))
	}

	return result
}

func settlementProjectLabel(line settlement.WeekLineDTO) string {
	switch {
	case line.RewardKind == enum.LedgerManualCredit:
		return "人工补发 · " + label(line.Title, "未记录补发事由")
	case line.Reward:
		return label(line.Project, "未命名奖励")
	case line.Creative:
		return "创作任务 · " + label(line.ProjectName, "未指定项目")
	default:
		return "分发任务 · " + label(line.Project, "未指定项目")
	}
}

func settlementPrices(lines []settlement.WeekLineDTO) []string {
	prices := make(map[string]int)
	var result []string
	var order []string
	for _, line := range lines {
		if line.Creative || line.Reward {
			amount, _ := decimal.NewFromString(line.AmountFen)
			result = append(result, line.Project+" "+settlementYuan(amount))
			continue
		}

		if prices[line.AmountFen] == 0 {
			order = append(order, line.AmountFen)
		}

		prices[line.AmountFen]++
	}

	for _, fen := range order {
		price, _ := decimal.NewFromString(fen)
		result = append(result, fmt.Sprintf("%s × %d 个平台", settlementYuan(price), prices[fen]))
	}

	return result
}

func settlementRewardTotals(lines []settlement.WeekLineDTO) []string {
	amounts := make(map[enum.LedgerKind]decimal.Decimal)
	for _, line := range lines {
		if line.Reward {
			amount, _ := decimal.NewFromString(line.AmountFen)
			amounts[line.RewardKind] = amounts[line.RewardKind].Add(amount)
		}
	}

	var totals []string
	for _, kind := range []enum.LedgerKind{enum.LedgerInviteReward, enum.LedgerCreatorReward} {
		if amount := amounts[kind]; amount.IsPositive() {
			name := "邀请奖励"
			if kind == enum.LedgerCreatorReward {
				name = "创作者激励"
			}

			totals = append(totals, name+" "+settlementYuan(amount))
		}
	}

	return totals
}
