package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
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

type reportWeekLink struct {
	Label    string
	URL      string
	Selected bool
}

type weeklyReportPage struct {
	Weeks []reportWeekLink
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
	if page.Path == statisticsRoute.Path {
		result.Weeks = statisticsWeeks(admin.services.Now(), report.Start, filter)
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

func statisticsWeeks(now time.Time, selected, filter string) []reportWeekLink {
	day := now.In(beijing)
	monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	labels := []string{"本周 ", "上周 ", "", ""}
	var weeks []reportWeekLink
	for index, label := range labels {
		start := monday.AddDate(0, 0, -7*index)
		date := start.Format(time.DateOnly)
		query := url.Values{
			"date": {date},
			"q":    {filter},
		}
		weeks = append(weeks, reportWeekLink{
			Label:    label + start.Format("01/02") + "–" + start.AddDate(0, 0, 6).Format("01/02"),
			URL:      statisticsRoute.Path + "?" + query.Encode(),
			Selected: date == selected,
		})
	}

	return weeks
}

func (page *weeklyReportPage) StatisticsHeaders() []string {
	return []string{"发布日期", "项目", "发布人", "发布平台", "发布形式", "发布渠道", "内容", "发布链接", "播放 / 浏览", "点赞", "评论", "收藏", "播放量怎么来的"}
}

// Each payment entry adds date, links, fee type, amount and posting status after the eleven summary columns.
func laborLinks(column int, value string) []string {
	if column < 12 || (column-12)%5 != 0 {
		return nil
	}

	return strings.Fields(value)
}
