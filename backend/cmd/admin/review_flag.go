package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/gin-gonic/gin"
	"strings"
)

func (admin *admin) markReviewPlatform(ctx *gin.Context, account identity.OperatorDTO, id string, choice submission.ReviewRevision) error {
	situation := ctx.PostForm("traffic_limited")
	handling := ctx.PostForm("keep_pay")
	if (situation != "0" && situation != "1") || (handling != "0" && handling != "1") {
		return app.Invalid("请选择情况和结算决定")
	}

	_, err := admin.services.DecidePlatform(ctx.Request.Context(), account.ID, id, submission.PlatformFlag{

		Platform: choice.Platform,
		Revision: choice.Revision,
		KeepPay:  handling == "1",
		Limited:  situation == "1",
		Reason:   strings.TrimSpace(ctx.PostForm("reason")),
	})
	return err
}
