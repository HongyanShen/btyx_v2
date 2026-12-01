package httpapi

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"net/http"
)

func AccountRoutes(service *accounts.Service, role enum.Role) []httpx.Route {
	base := "/me/accounts"
	if role == enum.RoleAdmin {
		base = "/users/:id/accounts"
	}

	member := func(ctx *gin.Context) string {
		if role == enum.RoleAdmin {
			return ctx.Param("id")
		}

		return CurrentUser(ctx)
	}

	return []httpx.Route{
		{
			Method: http.MethodGet,
			Path:   base,
			Label:  "查看分发账号",
			Handler: httpx.Adapt(func(ctx *gin.Context) (accounts.List, error) {
				return service.List(ctx.Request.Context(), member(ctx))
			}),
		},
		{
			Method: http.MethodPost,
			Path:   base,
			Label:  "绑定分发账号",
			Handler: httpx.JSON(func(ctx *gin.Context, in accounts.BindInput) (*httpx.NoData, error) {
				return nil, service.Bind(ctx.Request.Context(), CurrentUser(ctx), member(ctx), in)
			}),
		},
		{
			Method: http.MethodPost,
			Path:   base + "/:account/remove",
			Label:  "解绑分发账号",
			Handler: httpx.Adapt(func(ctx *gin.Context) (*httpx.NoData, error) {
				return nil, service.Remove(ctx.Request.Context(), CurrentUser(ctx), member(ctx), ctx.Param("account"))
			}),
		},
	}
}
