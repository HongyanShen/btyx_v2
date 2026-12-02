package main

import (
	"strconv"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"github.com/gin-gonic/gin"
)

type applicantProfile struct {
	Groups           []applicantAccountGroup
	ShowTasks        bool
	Tasks            []distributorTask
	ShowCreative     bool
	Creative         []creative.WorkDTO
	CreativeTotal    int
	CreativeToday    int
	CreativePage     int
	CreativeSelected bool
	Previous         string
	Next             string
	BlockLink        string
	BlockDate        string
	BlockReason      string
	BlockActor       string
}

type applicantAccountGroup struct {
	Platform enum.Platform
	Rows     []applicantAccount
}

type applicantAccount struct {
	Link      platformAccount
	Status    enum.EnrollmentStatus
	Label     string
	Reason    string
	TodayUsed int
}

func (admin *admin) applicantProfile(ctx *gin.Context, row enrollmentView) (*applicantProfile, error) {
	request := ctx.Request.Context()
	operator := currentOperator(ctx)
	profile := &applicantProfile{
		ShowTasks:    canCall(operator, reviewsRoute.Endpoint),
		ShowCreative: canCall(operator, creativeWorksRoute.Endpoint),
	}
	var registered []accounts.Account
	if canCall(operator, "GET /users/:id/accounts") {
		list, err := admin.services.Accounts.List(request, row.ID)
		if err != nil {
			return nil, err
		}

		registered = list.Accounts
	}

	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		group := applicantAccountGroup{Platform: platform}
		for _, account := range registered {
			addedAfterApproval := row.Status == enum.EnrollmentApproved && account.EnrollmentID == ""
			if account.Platform != platform || (account.EnrollmentID != row.EnrollmentID && !addedAfterApproval) {
				continue
			}

			group.Rows = append(group.Rows, applicantAccount{
				Link:      playerAccount(label(account.Handle, account.Nickname), platform),
				Status:    account.Status,
				Label:     enrollmentStatusText[account.Status],
				Reason:    account.Reason,
				TodayUsed: account.TodayUsed,
			})
		}

		if len(group.Rows) == 0 {
			values := row.PlatformAccounts[platform]
			if len(values) == 0 {
				value := row.UserDTO.Douyin
				if platform == enum.PlatformXiaohongshu {
					value = row.UserDTO.XHS
				}

				if value != "" {
					values = []string{value}
				}
			}

			for _, value := range values {
				group.Rows = append(group.Rows, applicantAccount{Link: playerAccount(value, platform)})
			}
		}

		profile.Groups = append(profile.Groups, group)
	}

	if profile.ShowTasks {
		tasks, err := admin.services.TodayDistributorTasks(request, row.ID)
		if err != nil {
			return nil, err
		}

		for _, item := range tasks {
			profile.Tasks = append(profile.Tasks, distributorTask{
				Title:       item.Title,
				Description: assignmentSourceLabels[item.Source] + " · " + assignmentStateLabels[item.Status],
			})
		}
	}

	if profile.ShowCreative {
		works, err := admin.services.Creative.Works(request, row.ID)
		if err != nil {
			return nil, err
		}

		const perPage = 10
		page, _ := strconv.Atoi(ctx.Query("creative_page"))
		profile.CreativeSelected = page > 0
		profile.CreativeTotal = len(works)
		today := admin.services.Day()
		for _, work := range works {
			if work.BusinessDate == today {
				profile.CreativeToday++
			}
		}

		last := max(1, (len(works)+perPage-1)/perPage)
		page = min(max(page, 1), last)
		profile.CreativePage = page
		profile.Creative = works[(page-1)*perPage : min(page*perPage, len(works))]
		query := ctx.Request.URL.Query()
		if page > 1 {
			query.Set("creative_page", strconv.Itoa(page-1))
			profile.Previous = enrollmentsRoute.Path + "?" + query.Encode()
		}

		if page < last {
			query.Set("creative_page", strconv.Itoa(page+1))
			profile.Next = enrollmentsRoute.Path + "?" + query.Encode()
		}
	}

	if row.Blocked && row.Status == enum.EnrollmentApproved {
		users, err := admin.services.Distributors(request, row.ID, false)
		if err != nil {
			return nil, err
		}

		if info := users[0].BlockInfo; info != nil {
			profile.BlockReason = info.Reason
			profile.BlockDate = dateText(info.At)
			profile.BlockActor = info.Operator
		}
	}

	if row.Status == enum.EnrollmentApproved && canViewPage(operator, distributorsRoute) && canCall(operator, distributorBlockPermission) {
		mode := "block"
		if row.Blocked {
			mode = "unblock"
		}

		profile.BlockLink = distributorLink(1, "", row.ID, mode)
	}

	return profile, nil
}
