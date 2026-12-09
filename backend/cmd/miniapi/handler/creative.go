package handler

import (
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
	"net/http"
)

func (handler *Handler) creativeCatalog(ctx *gin.Context) (creative.Catalog, error) {
	uid := httpapi.CurrentUser(ctx)
	result, err := handler.services.Creative.Catalog(ctx.Request.Context(), uid)
	if err == nil {
		result.AccountOptions, err = task.DisplayOptions(ctx.Request.Context(), handler.services.Client, uid, result.AccountOptions)
	}

	return result, err
}

func (handler *Handler) creativeClaim(ctx *gin.Context, input task.PublishingSelection) (string, error) {
	return handler.services.Creative.ClaimAccounts(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), ctx.GetHeader("Idempotency-Key"), input.Accounts)
}

func (handler *Handler) creativeSubmit(ctx *gin.Context, input creative.SubmitInput) (*httpx.NoData, error) {
	return nil, handler.services.Creative.Submit(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), input)
}

func (handler *Handler) creativeLinks(ctx *gin.Context, input creative.LinksInput) (*httpx.NoData, error) {
	return nil, handler.services.Creative.Links(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), input)
}

func (handler *Handler) creativeAppeal(ctx *gin.Context, input creative.AppealInput) (*httpx.NoData, error) {
	return nil, handler.services.Creative.SubmitAppeal(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), input)
}

func (handler *Handler) creativeAppeals(ctx *gin.Context) ([]submission.Appeal, error) {
	return handler.services.Creative.Appeals(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"))
}

func (handler *Handler) creativeRoutes() []httpx.Route {
	return []httpx.Route{
		{
			Method:  http.MethodGet,
			Path:    "/creative/works/:id/appeals",
			Handler: httpx.Adapt(handler.creativeAppeals),
		},
		{
			Method:  http.MethodPost,
			Path:    "/creative/works/:id/appeals",
			Handler: httpx.JSON(handler.creativeAppeal),
		},
		{
			Method:  http.MethodGet,
			Path:    "/creative/catalog",
			Label:   "",
			Handler: httpx.Adapt(handler.creativeCatalog),
		},
		{
			Method:  http.MethodPost,
			Path:    "/creative/tasks/:id/claim",
			Label:   "",
			Handler: httpx.JSON(handler.creativeClaim),
		},
		{
			Method:  http.MethodPost,
			Path:    "/creative/works/:id/submit",
			Label:   "",
			Handler: httpx.JSON(handler.creativeSubmit),
		},
		{
			Method:  http.MethodPost,
			Path:    "/creative/works/:id/links",
			Label:   "",
			Handler: httpx.JSON(handler.creativeLinks),
		},
	}
}
