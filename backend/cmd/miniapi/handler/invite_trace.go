package handler

import (
	"regexp"

	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"github.com/gin-gonic/gin"
)

var miniBuild = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){2}$`)
var shareID = regexp.MustCompile(`^[0-9a-f]{12}$`)
var shortInvite = regexp.MustCompile(`^[A-Za-z0-9]{4}$`)
var legacyInvite = regexp.MustCompile(`^[A-Za-z0-9]{27}$`)

func inviteValue(value string) string {
	switch {
	case value == "" || value == "-":
		return "-"
	case shortInvite.MatchString(value):
		return value
	case value == "legacy" || legacyInvite.MatchString(value):
		return "legacy"
	default:
		return "invalid"
	}
}

func logInviteTrace(ctx *gin.Context, stage, bodyInvite string) {
	build := ctx.GetHeader("X-Mini-Build")
	if !miniBuild.MatchString(build) {
		build = "unknown"
	}

	share := ctx.GetHeader("X-Invite-Share")
	if !shareID.MatchString(share) {
		share = ""
	}

	env := ctx.GetHeader("X-Mini-Env")
	switch env {
	case "develop", "trial", "release":
	default:
		env = "unknown"
	}

	logging.Info(ctx.Request.Context()).
		Str("stage", stage).
		Str("mini_build", build).
		Str("mini_env", env).
		Str("share_id", share).
		Str("launch_invite", inviteValue(ctx.GetHeader("X-Invite-Launch"))).
		Str("app_invite", inviteValue(ctx.GetHeader("X-Invite-App"))).
		Str("enter_invite", inviteValue(ctx.GetHeader("X-Invite-Enter"))).
		Str("page_invite", inviteValue(ctx.GetHeader("X-Invite-Page"))).
		Str("pending_invite", inviteValue(ctx.GetHeader("X-Invite-Pending"))).
		Str("body_invite", inviteValue(bodyInvite)).
		Msg("miniapp invitation trace")
}

func traceInviteProfile(ctx *gin.Context) {
	if ctx.Request.Method == "GET" && ctx.FullPath() == "/api/v1/me" {
		stage := ctx.GetHeader("X-Invite-Stage")
		switch stage {
		case "share", "restore", "missing":
			logInviteTrace(ctx, stage, "")
		}
	}

	ctx.Next()
}
