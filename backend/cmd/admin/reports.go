package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var laborRoute = workspacePage{
	Path:     "/reports/labor",
	Label:    "财务劳务报表",
	Endpoint: "GET /reports/labor",
}
var statisticsRoute = workspacePage{
	Path:     "/reports/statistics",
	Label:    "数据统计",
	Endpoint: "GET /reports/statistics",
}

type weeklyReportPage struct {
	Options  []settlement.StatisticsOption
	Projects []string
	Selected settlement.StatisticsFilter
	settlement.WeeklyReport
	CanRecord    bool
	CanFiles     bool
	CanReadLocal bool
	Username     string
	CSRF         string
	Filter       string
	Export       string
	Path         string
}

func (admin *admin) recordPlayback(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, statisticsRoute, "POST /reports/statistics/:id/playback") {
		return
	}

	value, err := strconv.Atoi(ctx.PostForm("plays"))
	if err != nil {
		admin.failure(ctx, http.StatusBadRequest, "请输入播放量")
		return
	}

	err = admin.services.RecordPlayback(ctx.Request.Context(), currentOperator(ctx).ID, ctx.Param("id"), settlement.PlaybackInput{
		Screenshot: ctx.PostForm("shot"),
		Plays:      &value,
	})
	if err != nil {
		status, message := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, message)
		return
	}

	query := url.Values{
		"date": {ctx.PostForm("date")},
		"q":    {ctx.PostForm("q")},
	}
	redirect(ctx, statisticsRoute.Path+"?"+query.Encode())
}

func (admin *admin) loadWeeklyReport(ctx *gin.Context, page workspacePage) (*weeklyReportPage, error) {
	date := ctx.Query("date")
	filter := ctx.Query("q")
	selected := settlement.StatisticsFilter{
		Project: ctx.Query("project"),
		Task:    ctx.Query("task"),
		Legacy:  filter,
	}
	var report settlement.WeeklyReport
	var err error
	if page.Path == laborRoute.Path {
		report, err = admin.services.LaborReport(ctx.Request.Context(), date, filter, false)
	} else {
		report, err = admin.services.StatisticsRange(ctx.Request.Context(), date, ctx.Query("end"), selected)
	}

	if err != nil {
		return nil, err
	}

	result := &weeklyReportPage{
		WeeklyReport: report,
		Filter:       filter,
		Selected:     selected,
		Path:         page.Path,
	}
	if page.Path == statisticsRoute.Path {
		result.Options, err = admin.services.StatisticsOptions(ctx.Request.Context())
		if err != nil {
			return nil, err
		}
	}

	for _, option := range result.Options {
		if len(result.Projects) == 0 || result.Projects[len(result.Projects)-1] != option.Project {
			result.Projects = append(result.Projects, option.Project)
		}

		if selected.Legacy != "" && selected.Project == "" {
			if option.Value == selected.Legacy {
				result.Selected.Project = option.Project
				result.Selected.Task = option.Value
			} else if option.Project == selected.Legacy {
				result.Selected.Project = option.Project
			}
		}
	}

	account := currentOperator(ctx)
	result.CanRecord = page.Path == statisticsRoute.Path && canCall(account, "POST /reports/statistics/:id/playback")
	result.CanFiles = canCall(account, "GET /files/:id/download")
	result.CanReadLocal = canCall(account, "GET /files/:id")
	result.Username = account.Username
	result.CSRF = csrfToken(sessionToken(ctx))
	if canCall(currentOperator(ctx), page.Endpoint+"/export") {
		query := url.Values{
			"date": {report.Start},
			"q":    {filter},
		}
		if page.Path == statisticsRoute.Path {
			query.Set("end", report.End)
			query.Set("project", selected.Project)
			query.Set("task", selected.Task)
		}

		result.Export = "/api/v1" + page.Path + "/export?" + query.Encode()
	}

	return result, nil
}

func (page *weeklyReportPage) StatisticsHeaders() []string {
	return []string{"发布日期", "项目", "发布人", "发布形式", "内容", "发布平台", "发布账号", "发布链接", "播放 / 浏览", "点赞", "评论", "收藏", "播放量怎么来的"}
}

// Each payment entry adds date, links, fee type, amount and posting status after the eleven summary columns.
func laborLinks(column int, value string) []string {
	if column < 12 || (column-12)%5 != 0 {
		return nil
	}

	return strings.Fields(value)
}
