package main

import (
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"net/http"
	"strconv"
	"strings"
)

func rewardYuan(fen string) string {
	v, err := decimal.NewFromString(fen)
	if err != nil {
		return ""
	}

	return v.Shift(-2).StringFixed(2)
}

func (admin *admin) saveRewardPolicy(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, distributionSettingsRoute, marketingSettingsPermission) {
		return
	}

	r := incentive.Rules{
		Hot:         ctx.PostForm("hot") == "on",
		Quality:     ctx.PostForm("quality") == "on",
		Volume:      ctx.PostForm("volume") == "on",
		InviteePays: ctx.PostForm("payer") == "invitee",
		Percent:     ctx.PostForm("commission_mode") == "percent",
	}
	for key, ptr := range map[string]*int{
		"videos":    &r.Videos,
		"top_n":     &r.TopN,
		"threshold": &r.HotThreshold,
	} {
		v, err := strconv.Atoi(ctx.PostForm(key))
		if err != nil {
			admin.failure(ctx, http.StatusBadRequest, "请填写有效条数或人数")
			return
		}

		*ptr = v
	}

	fields := map[string]*string{
		"invite": &r.InviteFen,
		"enroll": &r.EnrollmentFen,
		"fixed":  &r.FixedFen,
		"ten":    &r.TenFen,
		"thirty": &r.ThirtyFen,
	}
	for i := range 3 {
		fields["hot"+strconv.Itoa(i)] = &r.HotFen[i]
		fields["quality"+strconv.Itoa(i)] = &r.QualityFen[i]
	}

	for key, ptr := range fields {
		raw := ctx.PostForm(key)
		v, err := decimal.NewFromString(raw)
		if err != nil || !marketingAmount.MatchString(raw) {
			admin.failure(ctx, 400, "奖励金额最多保留两位小数")
			return
		}

		*ptr = v.Shift(2).String()
	}

	rate := ctx.PostForm("rate")
	pct, err := decimal.NewFromString(rate)
	if err != nil || !marketingAmount.MatchString(rate) || pct.GreaterThan(decimal.NewFromInt(100)) {
		admin.failure(ctx, 400, "抽佣比例须在 0%–100% 之间")
		return
	}

	r.BasisPoints = int(pct.Shift(2).IntPart())
	err = rewards.SavePolicy(ctx.Request.Context(), admin.services.Runtime, currentOperator(ctx).ID, r)
	admin.rewardResult(ctx, err, distributionSettingsPath+"#reward-settings")
}

func (admin *admin) publishCreatorMonth(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, distributionSettingsRoute, "POST /settlements") {
		return
	}

	places := rewards.Places{
		Hot:     make(map[string]int),
		Volume:  make(map[string]int),
		Quality: make(map[string]int),
	}
	for key, vals := range ctx.Request.PostForm {
		mode, id, ok := strings.Cut(key, ".")
		if !ok || len(vals) != 1 || vals[0] == "" {
			continue
		}

		dest := map[string]map[string]int{
			"hot":     places.Hot,
			"volume":  places.Volume,
			"quality": places.Quality,
		}[mode]
		pos, err := strconv.Atoi(vals[0])
		if dest == nil || err != nil || pos < 1 {
			admin.rewardResult(ctx, app.Invalid("请输入有效名次"), "")
			return
		}

		dest[id] = pos
	}

	month := ctx.PostForm("month")
	err := rewards.Publish(ctx.Request.Context(), admin.services.Runtime, currentOperator(ctx).ID, month, ctx.PostForm("token"), places)
	admin.rewardResult(ctx, err, distributionSettingsPath+"?month="+month+"#creator-month")
}

func (admin *admin) rewardResult(ctx *gin.Context, err error, path string) {
	if err != nil {
		status, msg := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, msg)
		return
	}

	redirect(ctx, path)
}
