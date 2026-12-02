package main

import (
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

type projectName struct {
	Name string `json:"name"`
}

type projectPicker struct {
	ID       string
	Selected string
	Projects []string
}

func (form *marketingDialog) ProjectPicker() projectPicker {
	return projectPicker{
		ID:       "marketing-project",
		Selected: form.Row.Project,
		Projects: form.Projects,
	}
}

func (page *creativePage) ProjectPicker() projectPicker {
	return projectPicker{
		ID:       "creative-project",
		Projects: page.Projects,
	}
}

func (admin *admin) addTaskProject(ctx *gin.Context, input projectName) (projectName, error) {
	account := admin.catalog.EffectiveGrants(httpapi.CurrentPrincipal(ctx).Operator)
	distribution := canViewPage(account, tasksRoute) && canCall(account, tasksRoute.Endpoint) && (canCall(account, "POST /tasks") || canCall(account, "POST /tasks/:id/versions"))
	creative := canViewPage(account, creativeTasksRoute) && canCall(account, creativeTasksRoute.Endpoint) && canCall(account, "POST /creative/tasks")
	if !distribution && !creative {
		return projectName{}, app.Forbidden("当前账号无权新增任务项目")
	}

	name, err := admin.services.AddProject(ctx.Request.Context(), account.ID, input.Name)
	return projectName{Name: name}, err
}
