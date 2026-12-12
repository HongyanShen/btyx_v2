package main

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

func (admin *admin) saveMarketingTask(ctx *gin.Context) {
	mode := "new"
	permission := "POST /tasks"
	action := ctx.Param("action")
	id := ctx.Param("id")
	switch action {
	case "offline", "offline-group":
		mode, permission = action, "POST /tasks/:id/visibility"
	case "versions":
		mode, permission = "edit", "POST /tasks/:id/versions"
	case "assign":
		mode, permission = "assign", "POST /tasks/:id/assign"
	case "":
	default:
		admin.failure(ctx, http.StatusNotFound, "页面不存在")
		return
	}

	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, tasksRoute, permission) {
		return
	}

	request := ctx.Request.Context()
	actor := currentOperator(ctx)
	var err error
	var success string
	switch mode {
	case "offline", "offline-group":
		count, offlineErr := admin.services.OfflineUnclaimed(request, actor.ID, id, mode == "offline-group")
		if offlineErr != nil {
			status, message := adminErrorMessage(ctx, offlineErr)
			admin.failure(ctx, status, message)
			return
		}

		success = fmt.Sprintf("已下架 %d 条未领取内容", count)
	case "assign":
		if !admin.allowPageAction(ctx, tasksRoute, "GET /users") {
			return
		}
		key := ctx.PostForm("key")
		err = admin.services.AssignDistributionMembers(request, actor.ID, id, distributionRecipients(ctx), key)
		success = "已指派，已计入所选发布账号的今日名额"
	case "new", "edit":
		input, inputErr := marketingFormInput(ctx)
		err = inputErr
		success = "已加入营销内容池"
		if err == nil && mode == "new" {
			members := distributionRecipients(ctx)
			if len(members) > 0 && (!admin.allowPageAction(ctx, tasksRoute, "POST /tasks/:id/assign") || !admin.allowPageAction(ctx, tasksRoute, "GET /users")) {
				return
			}

			inputs := []task.TaskInput{input}
			if ctx.PostForm("kind") == "images" {
				inputs, err = marketingImageItems(ctx, input)
			} else if ctx.PostForm("kind") == "video" && len(input.Files) > 0 {
				inputs = nil
				captions := ctx.PostFormArray("video_caption")
				for i, file := range input.Files {
					item := input
					item.Files = []string{file}
					if ctx.PostForm("caption_mode") == "each" {
						if len(captions) != len(input.Files) || strings.TrimSpace(captions[i]) == "" {
							err = app.Invalid("请填写每条视频的文案")
							break
						}

						body := splitMarketingBody(item.Body)
						body.Text = captions[i]
						item.Body = joinMarketingBody(body)
					}

					inputs = append(inputs, item)
				}
			}

			if err == nil {
				_, err = admin.services.CreateDistributionForMembers(request, actor.ID, inputs, members, ctx.PostForm("key"))
			}
		} else if err == nil {
			original, versionErr := admin.services.CurrentVersion(request, id)
			err = versionErr
			if err == nil && original.ID != ctx.PostForm("version_id") {
				err = app.Conflict("营销内容已更新，请刷新后重试")
			}

			if err == nil {
				input.ContentID = original.ContentID
				input.Deadline = original.Deadline
				if splitMarketingBody(input.Body) == splitMarketingBody(original.Body) {
					input.Body = original.Body
				}

				_, err = admin.services.PublishVersion(request, actor.ID, id, input)
			}

			success = "已保存修改"
		}
	}

	if err != nil {
		admin.marketingActionError(ctx, mode, id, err)
		return
	}

	admin.finishMarketing(ctx, success)
}

func marketingImageItems(ctx *gin.Context, input task.TaskInput) ([]task.TaskInput, error) {
	counts := ctx.PostFormArray("image_count")
	if len(counts) == 0 {
		counts = []string{strconv.Itoa(len(input.Files))}
	}

	captions := ctx.PostFormArray("image_caption")
	separate := ctx.PostForm("caption_mode") == "each"
	if separate && len(captions) != len(counts) {
		return nil, app.Invalid("请填写每条图文的发布文案")
	}

	offset := 0
	var items []task.TaskInput
	for i, raw := range counts {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 9 || offset+n > len(input.Files) {
			return nil, app.Invalid("每条图文须上传 1 至 9 张图片")
		}

		item := input
		item.Files = input.Files[offset : offset+n]
		if separate {
			body := splitMarketingBody(input.Body)
			body.Text = strings.TrimSpace(captions[i])
			if body.Text == "" {
				return nil, app.Invalid("请填写每条图文的发布文案")
			}

			item.Body = joinMarketingBody(body)
		}

		items = append(items, item)
		offset += n
	}

	if offset != len(input.Files) {
		return nil, app.Invalid("图文图片数量已变化，请重试")
	}

	return items, nil
}

func distributionRecipients(ctx *gin.Context) []task.DistributionRecipient {
	var recipients []task.DistributionRecipient
	for _, slot := range ctx.PostFormArray("user_id") {
		uid, _, _ := strings.Cut(slot, "@")
		choices := make(map[enum.Platform]string)
		for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
			if account := ctx.PostForm("account_" + slot + "_" + string(platform)); account != "" {
				choices[platform] = account
			}
		}

		number, _ := strconv.Atoi(ctx.PostForm("material_" + slot))

		recipients = append(recipients, task.DistributionRecipient{
			MaterialNumber: number,
			UserID:         uid,
			Accounts:       choices,
		})
	}

	return recipients
}

func marketingFormInput(ctx *gin.Context) (task.TaskInput, error) {
	platforms := []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu}
	choice := ctx.PostForm("platform")
	if choice != "both" && !enum.Platform(choice).Valid() {
		return task.TaskInput{}, app.Invalid("请选择发布平台")
	}

	if choice != "both" {
		platforms = []enum.Platform{enum.Platform(choice)}
	}

	copy := ctx.PostForm("body")
	minimum := ctx.PostForm("minimum_topics")
	if strings.TrimSpace(copy) == "" && ctx.PostForm("caption_mode") != "each" {
		return task.TaskInput{}, app.Invalid("请填写分发语")
	}

	if minimum != "" {
		count, err := strconv.Atoi(minimum)
		if err != nil || count < 0 {
			return task.TaskInput{}, app.Invalid("话题数量请输入整数")
		}
	}

	body := marketingCopy{
		Text:    copy,
		Tags:    strings.TrimSpace(ctx.PostForm("topics")),
		Mention: strings.TrimSpace(ctx.PostForm("mention")),
		Minimum: minimum,
	}

	return task.TaskInput{
		Title:     ctx.PostForm("title"),
		Body:      joinMarketingBody(body),
		Project:   strings.TrimSpace(ctx.PostForm("project")),
		Files:     append([]string{}, ctx.PostFormArray("files")...),
		Platforms: platforms,
		Tags:      append([]string{}, ctx.PostFormArray("tags")...),
	}, nil
}

var marketingHours = regexp.MustCompile(`^[0-9]+(?:\.[05])?$`)

func (admin *admin) saveMarketingSettings(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, tasksRoute, marketingSettingsPermission) {
		return
	}

	mode := ctx.PostForm("mode")
	input, err := marketingSettingsInput(ctx, mode)
	if err == nil {
		_, err = admin.services.UpdateMarketingSettings(ctx.Request.Context(), currentOperator(ctx).ID, input)
	}

	if err != nil {
		admin.marketingActionError(ctx, mode, "", err)
		return
	}

	admin.finishMarketing(ctx, "营销设置已保存")
}

func marketingSettingsInput(ctx *gin.Context, mode string) (task.MarketingSettingsInput, error) {
	var input task.MarketingSettingsInput
	switch mode {
	case "price":
		value, err := marketingPriceInput(ctx.PostForm("price"))
		if err != nil {
			return input, err
		}
		price := value.String()
		input.PriceFen = &price
	case "visibility":
		online, err := strconv.ParseBool(ctx.PostForm("online"))
		if err != nil {
			return input, app.Invalid("请选择营销分发状态")
		}
		input.Online = &online
	case "expiry":
		expiry := enum.MarketingExpiryMode(ctx.PostForm("expiry_mode"))
		if !expiry.Valid() {
			return input, app.Invalid("请选择失效规则")
		}
		input.ExpiryMode = &expiry
		if expiry == enum.MarketingExpiryFixedDuration {
			raw := strings.TrimSpace(ctx.PostForm("hours"))
			hours, err := decimal.NewFromString(raw)
			if err != nil || !marketingHours.MatchString(raw) || hours.LessThan(decimal.RequireFromString("0.5")) || hours.GreaterThan(decimal.NewFromInt(24)) {
				return input, app.Invalid("固定时长须在 0.5 至 24 小时之间，以半小时为单位")
			}

			minutes := int(hours.Mul(decimal.NewFromInt(60)).IntPart())
			input.ExpiryMinutes = &minutes
		}
	default:
		return input, app.Invalid("请填写要修改的营销设置")
	}

	return input, nil
}

func (admin *admin) finishMarketing(ctx *gin.Context, success string) {
	if !partialRequest(ctx) {
		redirect(ctx, tasksRoute.Path+"?"+ctx.Request.URL.Query().Encode())
		return
	}

	data := admin.workspace(ctx, tasksRoute)
	page, err := admin.loadMarketing(ctx)
	if err != nil {
		status, message := adminErrorMessage(ctx, err)
		data.Error = message
		admin.renderWorkspace(ctx, status, data)
		return
	}

	data.Tasks = page
	data.Success = success
	admin.renderWorkspace(ctx, http.StatusOK, data)
}

func (admin *admin) marketingActionError(ctx *gin.Context, mode, id string, actionErr error) {
	status, message := adminErrorMessage(ctx, actionErr)
	if mode == "expiry" {
		admin.failure(ctx, status, message)
		return
	}

	query := ctx.Request.URL.Query()
	query.Set("dialog", mode)
	query.Set("member", id)
	query.Set("price", ctx.PostForm("price"))
	ctx.Request.URL.RawQuery = query.Encode()
	page, err := admin.loadMarketing(ctx)
	if err != nil || page.Dialog == nil {
		admin.failure(ctx, status, message)
		return
	}

	form := page.Dialog
	form.Error = message
	if mode == "new" || mode == "edit" {
		form.Row.ID = ctx.PostForm("version_id")
		form.Row.Title = ctx.PostForm("title")
		form.Row.Project = ctx.PostForm("project")
		form.Row.Copy = marketingCopy{
			Text:    ctx.PostForm("body"),
			Tags:    ctx.PostForm("topics"),
			Mention: ctx.PostForm("mention"),
			Minimum: ctx.PostForm("minimum_topics"),
		}
		form.Row.Files = ctx.PostFormArray("files")
		form.Attachments = contentAttachments(form.Row.Files)
		form.MediaKind = ctx.PostForm("kind")
		form.Platform = ctx.PostForm("platform")
		selected := ctx.PostFormArray("tags")
		for i := range form.Choices {
			form.Choices[i].Selected = slices.Contains(selected, form.Choices[i].Key)
		}
	}

	if mode == "assign" || mode == "new" {
		form.Key = ctx.PostForm("key")
		form.CaptionMode = ctx.PostForm("caption_mode")
		form.Captions = ctx.PostFormArray("video_caption")
		for position, member := range distributionRecipients(ctx) {
			uid := member.UserID
			index := slices.IndexFunc(form.Editors, func(person recipientChoice) bool { return person.Key == uid })
			if index >= 0 {
				if form.Editors[index].Selected {
					choice := form.Editors[index]
					choice.Key = ctx.PostFormArray("user_id")[position]
					form.Editors = append(form.Editors, choice)
					index = len(form.Editors) - 1
				}

				form.Editors[index].MaterialNumber = member.MaterialNumber
				form.Editors[index].Selected = true
				form.Editors[index].SelectedAccounts = member.Accounts
				form.Recipients = append(form.Recipients, form.Editors[index])
			}
		}
	}

	if partialRequest(ctx) {
		ctx.Header("X-Admin-Form", "marketing")
		admin.render(ctx, status, "marketing-dialog", form)
		return
	}

	data := admin.workspace(ctx, tasksRoute)
	data.Tasks = page
	admin.renderWorkspace(ctx, status, data)
}
