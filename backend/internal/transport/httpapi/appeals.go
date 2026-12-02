package httpapi

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"net/http"
)

func AppealRoutes(service *submission.Service, role enum.Role) []httpx.Route {
	if role == enum.RoleAdmin {
		return []httpx.Route{
			{
				Method: http.MethodGet,
				Path:   "/traffic-appeals",
				Label:  "查看结算异常申诉",
				Handler: httpx.Adapt(func(ctx *gin.Context) ([]submission.Appeal, error) {
					return service.Appeals(ctx.Request.Context(), "", ctx.Query("submission"))
				}),
			},
			{
				Method: http.MethodPost,
				Path:   "/traffic-appeals/:id/review",
				Label:  "审核结算异常申诉",
				Handler: httpx.JSON(func(ctx *gin.Context, in submission.AppealDecision) (*httpx.NoData, error) {
					return nil, service.ReviewAppeal(ctx.Request.Context(), CurrentUser(ctx), ctx.Param("id"), in)
				}),
			},
		}
	}

	return []httpx.Route{
		{
			Method: http.MethodGet,
			Path:   "/me/traffic-appeals",
			Handler: httpx.Adapt(func(ctx *gin.Context) ([]submission.Appeal, error) {
				return service.Appeals(ctx.Request.Context(), CurrentUser(ctx), ctx.Query("submission"))
			}),
		},
		{
			Method: http.MethodPost,
			Path:   "/submissions/:id/appeal",
			Handler: httpx.JSON(func(ctx *gin.Context, in submission.AppealInput) (*httpx.NoData, error) {
				return nil, service.SubmitAppeal(ctx.Request.Context(), CurrentUser(ctx), ctx.Param("id"), in)
			}),
		},
	}
}
