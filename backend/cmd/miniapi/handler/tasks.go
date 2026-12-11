package handler

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

type completeStepInput struct {
	Step enum.TaskStep `json:"step"`
}

func (handler *Handler) todayAvailability(ctx *gin.Context) (task.TodayAvailabilityDTO, error) {
	query := task.GroupQuery{
		IncludeHome:   ctx.Query("home") == "1",
		HomeAfter:     ctx.Query("home_after"),
		Paged:         ctx.Query("group_page") == "1",
		After:         ctx.Query("after"),
		ID:            ctx.Query("group_id"),
		PreviewFileID: ctx.Query("preview_file_id"),
	}
	uid := httpapi.CurrentUser(ctx)
	result, err := handler.services.TodayGroupPage(ctx.Request.Context(), uid, query)
	if err == nil {
		result.AccountOptions, err = task.DisplayOptions(ctx.Request.Context(), handler.services.Client, uid, result.AccountOptions)
	}

	return result, err
}

func (handler *Handler) claimTask(ctx *gin.Context, input task.ClaimInput) (task.AssignmentDTO, error) {
	return handler.services.ClaimTodayAccounts(
		ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.GetHeader("Idempotency-Key"), input,
	)
}

func (handler *Handler) cancelAssignment(ctx *gin.Context) (*httpx.NoData, error) {
	return nil, handler.services.CancelAssignment(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"))
}

func (handler *Handler) cancelCreative(ctx *gin.Context) (*httpx.NoData, error) {
	return nil, handler.services.Creative.Cancel(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"))
}

func (handler *Handler) completeStep(ctx *gin.Context, input completeStepInput) (*httpx.NoData, error) {
	return nil, handler.services.CompleteStep(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), input.Step)
}

func (handler *Handler) submit(ctx *gin.Context, input submission.SubmitInput) (*httpx.NoData, error) {
	if err := handler.checkOwnedFile(ctx, input.Screenshot); err != nil {
		return nil, err
	}

	return nil, handler.services.Submit(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), input)
}
