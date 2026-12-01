package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"strconv"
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
	var report settlement.WeeklyReport
	var err error
	if page.Path == laborRoute.Path {
		report, err = admin.services.LaborReport(ctx.Request.Context(), date, filter, false)
	} else {
		report, err = admin.services.StatisticsReport(ctx.Request.Context(), date, filter)
	}

	if err != nil {
		return nil, err
	}

	result := &weeklyReportPage{
		WeeklyReport: report,
		Filter:       filter,
		Path:         page.Path,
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
		result.Export = "/api/v1" + page.Path + "/export?" + query.Encode()
	}

	return result, nil
}
