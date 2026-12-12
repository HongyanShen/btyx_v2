package main

import (
	"errors"
	"slices"

	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/ent/feedback"
	"baituber.cn/yanxuan/v2/ent/submission"
	"baituber.cn/yanxuan/v2/ent/userenrollment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

type menuDefinition struct {
	Label string
	Paths []string
}

func navigation(account identity.OperatorDTO, selected string) []navigationGroup {
	menus := []menuDefinition{
		{
			Label: "营销分发",
			Paths: []string{"/tasks", creativeTasksRoute.Path, creativeWorksRoute.Path, "/users", "/users/manage", "/reviews", "/settlements", laborRoute.Path, statisticsRoute.Path, "/withdrawals", creatorRewardsPath, distributionSettingsPath},
		},
		{
			Label: "报名审核",
			Paths: []string{"/admin/realname"},
		},
		{
			Label: "通用管理",
			Paths: []string{"/ledger", "/agreements", "/feedback", "/audits", "/operators"},
		},
	}
	if selected == "/contents" && canViewPage(account, workspacePages[0]) {
		selected = "/tasks"
	}

	var groups []navigationGroup
	for _, menu := range menus {
		var entries []navigationEntry
		for _, path := range menu.Paths {
			index := slices.IndexFunc(workspacePages, func(page workspacePage) bool {
				return page.Path == path
			})
			if index >= 0 && canViewPage(account, workspacePages[index]) && canCall(account, workspacePages[index].Endpoint) {
				entries = append(entries, navigationEntry{
					Label:    workspacePages[index].Label,
					Path:     path,
					Selected: path == selected,
				})
			}
		}

		if len(entries) == 0 {
			continue
		}

		groups = append(groups, navigationGroup{
			Open:    slices.ContainsFunc(entries, func(entry navigationEntry) bool { return entry.Selected }),
			Label:   menu.Label,
			Entries: entries,
		})
	}

	return groups
}

func (admin *admin) navigationPending(ctx *gin.Context) (map[string]int, error) {
	account := admin.catalog.EffectiveGrants(httpapi.CurrentPrincipal(ctx).Operator)
	return admin.pendingCounts(ctx, navigation(account, ""))
}

func (admin *admin) pendingCounts(ctx *gin.Context, groups []navigationGroup) (map[string]int, error) {
	request := ctx.Request.Context()
	counts := make(map[string]int)
	var queryErr error
	for _, group := range groups {
		for _, entry := range group.Entries {
			var count int
			var err error
			switch entry.Path {
			case creativeWorksRoute.Path:
				count, err = admin.services.Client.CreativeWork.Query().Where(creativework.StatusIn(enum.CreativePending, enum.CreativeLinksReview)).Count(request)
			case distributorsRoute.Path:
				count, err = admin.services.Client.DistributionAccount.Query().Where(distributionaccount.ReviewStatusEQ(enum.EnrollmentPending), distributionaccount.EnrollmentIDEQ("")).Count(request)
			case enrollmentsRoute.Path:
				count, err = admin.services.Client.UserEnrollment.Query().Where(userenrollment.StatusEQ(enum.EnrollmentPending)).Count(request)
			case reviewsRoute.Path:
				count, err = admin.services.Client.Submission.Query().Where(submission.StatusEQ(enum.SubmissionPending)).Count(request)
			case feedbackRoute.Path:
				count, err = admin.services.Client.Feedback.Query().Where(feedback.StatusEQ(enum.FeedbackOpen)).Count(request)
			default:
				continue
			}

			if err != nil {
				queryErr = errors.Join(queryErr, err)
				continue
			}

			counts[entry.Path] = count
		}
	}

	return counts, queryErr
}
