package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/gin-gonic/gin"
)

type reviewFlagForm struct {
	VersionID string
	Copy      marketingCopy
	Media     string
	Original  string
	Files     []string
	Limited   bool
	CanUpload bool
}

func (admin *admin) loadReviewFlag(ctx *gin.Context, account identity.OperatorDTO, dialog *reviewDialog) error {
	version, err := admin.services.CurrentVersion(ctx.Request.Context(), dialog.Row.TaskID)
	if err != nil {
		var detail *app.Error
		if errors.As(err, &detail) && detail.Status == http.StatusNotFound {
			dialog.KeepPay = true
			return nil
		}

		return err
	}

	flag := reviewFlagForm{
		VersionID: version.ID,
		Copy:      splitMarketingBody(version.Body),
		Media:     "素材",
		Original:  "暂无附件",
		CanUpload: canCall(account, "POST /files/uploads") && canCall(account, "POST /files/:id/complete"),
	}
	switch marketingMedia(version) {
	case "视频":
		flag.Media = "视频"
		flag.Original = "原视频"
		if canCall(account, "GET /files/:id/download") {
			file, err := admin.services.FileForRead(ctx.Request.Context(), account.ID, enum.RoleAdmin, version.Files[0])
			if err == nil {
				flag.Original = file.Name
			}
		}
	case "图文":
		flag.Media = "图片"
		flag.Original = strconv.Itoa(len(version.Files)) + " 张图（原图）"
	default:
		if len(version.Files) > 0 {
			flag.Original = strconv.Itoa(len(version.Files)) + " 个原附件"
		}
	}

	dialog.Flag = flag
	return nil
}

func postedReviewCopy(ctx *gin.Context, base marketingCopy) marketingCopy {
	base.Text = strings.TrimSpace(ctx.PostForm("body"))
	base.Tags = strings.TrimSpace(ctx.PostForm("topics"))
	base.Mention = strings.TrimSpace(ctx.PostForm("mention"))
	return base
}

func (admin *admin) markReviewPlatform(ctx *gin.Context, account identity.OperatorDTO, id string, choice submission.ReviewRevision) error {
	request := ctx.Request.Context()
	situation := ctx.PostForm("traffic_limited")
	handling := ctx.PostForm("keep_pay")
	if (situation != "0" && situation != "1") || (handling != "0" && handling != "1") {
		return app.Invalid("请选择情况和处理方式")
	}

	flag := submission.PlatformFlag{
		Platform: choice.Platform,
		Revision: choice.Revision,
		Reason:   "违规",
		Limited:  situation == "1",
		KeepPay:  handling == "1",
	}
	if flag.Limited {
		flag.Reason = "限流"
	}

	if !flag.KeepPay {
		work, err := admin.services.AdminAssignment(request, id)
		if err != nil {
			return err
		}

		version, err := admin.services.CurrentVersion(request, work.TaskID)
		if err != nil {
			return err
		}

		base := splitMarketingBody(version.Body)
		edited := postedReviewCopy(ctx, base)
		if edited.Text == "" {
			return app.Invalid("请填写分发语")
		}

		material := &submission.ReissueMaterial{
			VersionID: ctx.PostForm("version_id"),
			Body:      version.Body,
			Files:     ctx.PostFormArray("files"),
		}
		if len(material.Files) > 0 && !(canCall(account, "POST /files/uploads") && canCall(account, "POST /files/:id/complete")) {
			return app.Forbidden("当前账号无权更换素材")
		}

		if edited != base {
			material.Body = joinMarketingBody(edited)
		}

		flag.Material = material
	}

	_, err := admin.services.MarkPlatform(request, account.ID, id, flag)
	return err
}
