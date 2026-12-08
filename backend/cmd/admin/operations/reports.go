package operations

import (
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
	"net/http"
)

func (handler *Handler) reportRoutes() []httpx.Route {
	routes := []httpx.Route{{
		Method: http.MethodPost,
		Path:   "/reports/statistics/:id/playback",
		Label:  "按截图录入播放量",
		Handler: httpx.JSON(func(ctx *gin.Context, in settlement.PlaybackInput) (*httpx.NoData, error) {
			return nil, handler.services.RecordPlayback(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), in)
		}),
	}}
	for _, kind := range []string{"labor", "statistics"} {
		path := "/reports/" + kind
		name := "数据统计"
		if kind == "labor" {
			name = "每周应付劳务报表"
		}

		read := func(ctx *gin.Context, full bool) (settlement.WeeklyReport, error) {
			if kind == "labor" {
				return handler.services.LaborReport(ctx.Request.Context(), ctx.Query("date"), ctx.Query("q"), full)
			}

			return handler.services.StatisticsRange(ctx.Request.Context(), ctx.Query("date"), ctx.Query("end"), settlement.StatisticsFilter{
				Project: ctx.Query("project"),
				Task:    ctx.Query("task"),
				Legacy:  ctx.Query("q"),
			})
		}
		routes = append(routes, httpx.Route{

			Method: http.MethodGet,
			Path:   path,
			Label:  "查看" + name,

			Handler: httpx.Adapt(func(ctx *gin.Context) (settlement.WeeklyReport, error) {
				ctx.Header("Cache-Control", "private, no-store")
				return read(ctx, false)
			}),
		}, httpx.Route{

			Method: http.MethodGet,
			Path:   path + "/export",
			Label:  "导出" + name,

			Handler: httpx.Adapt(func(ctx *gin.Context) (httpx.DownloadResponse, error) {
				ctx.Header("Cache-Control", "private, no-store")
				report, err := read(ctx, true)
				if err != nil {
					return httpx.DownloadResponse{}, err
				}

				data, err := settlement.ReportWorkbook(report)
				return httpx.DownloadResponse{
					Name:      name + "_" + report.Start + "_" + report.End + ".xlsx",
					MediaType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
					Data:      data,
				}, err
			}),
		})
	}

	return routes
}
