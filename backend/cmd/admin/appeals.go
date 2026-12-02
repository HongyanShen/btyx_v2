package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"github.com/gin-gonic/gin"
	"net/http"
)

var appealsRoute = workspacePage{
	Path:     "/traffic-appeals",
	Label:    "限流申诉",
	Endpoint: "GET /traffic-appeals",
}

type appealsPage struct {
	Rows         []submission.Appeal
	CanReview    bool
	CanFiles     bool
	CanReadLocal bool
	Username     string
	CSRF         string
}

func (admin *admin) loadAppeals(ctx *gin.Context) (*appealsPage, error) {
	rows, err := admin.services.Appeals(ctx.Request.Context(), "", "")
	account := currentOperator(ctx)
	return &appealsPage{
		Rows:         rows,
		CanReview:    canCall(account, "POST /traffic-appeals/:id/review"),
		CanFiles:     canCall(account, "GET /files/:id/download"),
		CanReadLocal: canCall(account, "GET /files/:id"),
		Username:     account.Username,
		CSRF:         csrfToken(sessionToken(ctx)),
	}, err
}

func (admin *admin) decideAppeal(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, appealsRoute, "POST /traffic-appeals/:id/review") {
		return
	}

	action := ctx.PostForm("decision")
	if action != "approve" && action != "reject" {
		admin.failure(ctx, http.StatusBadRequest, "请选择审核结果")
		return
	}

	in := submission.AppealDecision{
		Approve: action == "approve",
		Reason:  ctx.PostForm("reason"),
	}
	if err := admin.services.ReviewAppeal(ctx.Request.Context(), currentOperator(ctx).ID, ctx.Param("id"), in); err != nil {
		status, message := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, message)
		return
	}

	redirect(ctx, appealsRoute.Path)
}

func (admin *admin) decideCreativeAppeal(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, creativeWorksRoute, "POST /creative/works/:id/review") {
		return
	}

	action := ctx.PostForm("decision")
	if action != "approve" && action != "reject" {
		admin.failure(ctx, http.StatusBadRequest, "请选择审核结果")
		return
	}

	in := submission.AppealDecision{
		Approve: action == "approve",
		Reason:  ctx.PostForm("reason"),
	}
	if err := admin.services.Creative.DecideAppeal(ctx.Request.Context(), currentOperator(ctx).ID, ctx.Param("id"), in); err != nil {
		status, message := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, message)
		return
	}

	redirect(ctx, creativeWorksRoute.Path+"?state=appeals")
}
