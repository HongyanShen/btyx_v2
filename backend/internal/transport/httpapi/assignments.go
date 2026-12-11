package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"baituber.cn/yanxuan/v2/internal/domain/enrollmentstate"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"baituber.cn/yanxuan/v2/internal/platform/listfilter"
	"github.com/gin-gonic/gin"
)

type assignmentHandler struct {
	service *task.Service
}

func AssignmentRoutes(service *task.Service) []httpx.Route {
	handler := &assignmentHandler{
		service: service,
	}
	return []httpx.Route{
		{
			Method:  http.MethodGet,
			Path:    "/assignments",
			Label:   "查看任务执行列表",
			Handler: httpx.Adapt(handler.listAssignments),
		},
		{
			Method:  http.MethodGet,
			Path:    "/assignments/:id",
			Label:   "查看任务执行详情",
			Handler: httpx.Adapt(handler.getAssignment),
		},
	}
}

func ReviewFilters(params url.Values) task.ReviewFilter {
	return task.ReviewFilter{
		Status:   listfilter.Read(params, "status", "all"),
		Platform: listfilter.Read(params, "platform", ""),
		TaskID:   listfilter.Read(params, "task_id", ""),
	}
}

func (handler *assignmentHandler) listAssignments(ctx *gin.Context) ([]task.AssignmentDTO, error) {
	principal := CurrentPrincipal(ctx)
	if value, paged := ctx.GetQuery("page"); paged && principal.Role == enum.RoleAdmin {
		page, err := strconv.Atoi(value)
		if err != nil {
			return nil, app.Invalid("分页参数无效")
		}

		rows, total, err := handler.service.FilteredReviewPage(ctx.Request.Context(), page, ReviewFilters(ctx.Request.URL.Query()))
		if err != nil {
			return nil, err
		}

		ctx.Header("X-Total-Count", strconv.Itoa(total))
		return rows, nil
	}

	if principal.Role != enum.RoleAdmin {
		canViewDetails, err := enrollmentstate.CanViewTaskDetails(ctx, handler.service.Client, principal.ID)
		if err != nil || !canViewDetails {
			return []task.AssignmentDTO{}, err
		}
	}

	return handler.service.Assignments(ctx.Request.Context(), principal.ID, principal.Role)
}

func (handler *assignmentHandler) getAssignment(ctx *gin.Context) (task.AssignmentDTO, error) {
	principal := CurrentPrincipal(ctx)
	if principal.Role == enum.RoleAdmin {
		return handler.service.AdminAssignment(ctx.Request.Context(), ctx.Param("id"))
	}

	canViewDetails, err := enrollmentstate.CanViewTaskDetails(ctx, handler.service.Client, principal.ID)
	if err != nil {
		return task.AssignmentDTO{}, err
	}

	if !canViewDetails {
		return task.AssignmentDTO{}, app.Forbidden("请先完成实名及报名审核")
	}

	return handler.service.Assignment(ctx.Request.Context(), principal.ID, ctx.Param("id"))
}
