package main

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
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
		Hot:                ctx.PostForm("hot") == "on",
		Quality:            ctx.PostForm("quality") == "on",
		Volume:             ctx.PostForm("volume") == "on",
		HotDescription:     strings.TrimSpace(ctx.PostForm("hot_description")),
		QualityDescription: strings.TrimSpace(ctx.PostForm("quality_description")),
		VolumeDescription:  strings.TrimSpace(ctx.PostForm("volume_description")),
		HotName:            strings.TrimSpace(ctx.PostForm("hot_name")),
		VolumeName:         strings.TrimSpace(ctx.PostForm("volume_name")),
		QualityName:        strings.TrimSpace(ctx.PostForm("quality_name")),
	}
	if r.HotName == "" || r.VolumeName == "" || r.QualityName == "" {
		admin.rewardResult(ctx, app.Invalid("请填写激励名称"), "")
		return
	}

	topN, err := strconv.Atoi(ctx.PostForm("top_n"))
	if err != nil {
		admin.rewardResult(ctx, app.Invalid("请填写榜单展示人数"), "")
		return
	}

	r.TopN = topN

	fields := map[string]*string{
		"invite":      &r.InviteFen,
		"enroll":      &r.EnrollmentFen,
		"first_order": &r.FirstOrderFen,
	}

	for _, mode := range []string{"hot", "quality", "volume"} {
		count, err := strconv.Atoi(ctx.PostForm(mode + "_count"))
		if err != nil || count < 1 || count > 1000 {
			admin.rewardResult(ctx, app.Invalid("每种激励需设置 1–1000 个奖励档位"), "")
			return
		}

		for index := range count {
			key := mode + strconv.Itoa(index)
			prize, err := readPrize(ctx, key)
			if err != nil {
				admin.rewardResult(ctx, err, "")
				return
			}

			switch mode {
			case "hot":
				r.HotPrizes = append(r.HotPrizes, prize)
			case "quality":
				r.QualityPrizes = append(r.QualityPrizes, prize)
			case "volume":
				threshold, err := strconv.Atoi(ctx.PostForm(key + "_threshold"))
				if err != nil || threshold <= 0 {
					admin.rewardResult(ctx, app.Invalid("接单档位门槛须为正整数"), "")
					return
				}

				r.VolumeTiers = append(r.VolumeTiers, incentive.VolumeTier{
					Threshold: threshold,
					Prize:     prize,
				})
			}
		}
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

	err = rewards.SavePolicy(ctx.Request.Context(), admin.services.Runtime, currentOperator(ctx).ID, r)
	admin.rewardResult(ctx, err, distributionSettingsPath+"#reward-settings")
}

func (admin *admin) publishCreatorMonth(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, creatorRewardsRoute, publishCreatorPermission) {
		return
	}

	places := rewards.Places{
		Hot:     make(map[string]int),
		Volume:  make(map[string]int),
		Quality: make(map[string]int),
	}
	for key, vals := range ctx.Request.PostForm {
		mode, id, ok := strings.Cut(key, ".")
		if !ok || (len(vals) == 1 && vals[0] == "") {
			continue
		}

		if len(vals) != 1 {
			admin.rewardResult(ctx, app.Invalid("名次重复"), "")
			return
		}

		dest := map[string]map[string]int{
			"hot":     places.Hot,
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
	admin.rewardResult(ctx, err, creatorRewardsPath+"?month="+month)
}

func (admin *admin) rewardResult(ctx *gin.Context, err error, path string) {
	if err != nil {
		status, msg := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, msg)
		return
	}

	redirect(ctx, path)
}

type prizeTierField struct {
	Key       string
	Label     string
	Threshold int
	Prize     incentive.Prize
}

type prizeTierGroup struct {
	Key   string
	Title string
	Tiers []prizeTierField
}

func creatorPrizeGroups(r incentive.Rules) []prizeTierGroup {
	groups := []prizeTierGroup{
		{
			Key:   "hot",
			Title: r.HotName,
		},
		{
			Key:   "quality",
			Title: r.QualityName,
		},
		{
			Key:   "volume",
			Title: r.VolumeName,
		},
	}
	for index, prizes := range [][]incentive.Prize{r.HotPrizes, r.QualityPrizes} {
		group := &groups[index]
		for position, prize := range prizes {
			group.Tiers = append(group.Tiers, prizeTierField{
				Key:   group.Key + strconv.Itoa(position),
				Label: "第 " + strconv.Itoa(position+1) + " 名",
				Prize: prize,
			})
		}
	}

	for position, tier := range r.VolumeTiers {
		groups[2].Tiers = append(groups[2].Tiers, prizeTierField{
			Key:       "volume" + strconv.Itoa(position),
			Label:     "档位 " + strconv.Itoa(position+1),
			Threshold: tier.Threshold,
			Prize:     tier.Prize,
		})
	}

	return groups
}

func readPrize(ctx *gin.Context, key string) (incentive.Prize, error) {
	p := incentive.Prize{
		Kind: enum.PrizeKind(ctx.PostForm(key + "_type")),
		Name: strings.TrimSpace(ctx.PostForm(key + "_name")),
		Unit: strings.TrimSpace(ctx.PostForm(key + "_unit")),
	}
	raw := strings.TrimSpace(ctx.PostForm(key + "_quantity"))
	if p.Kind == enum.PrizeCash {
		if !marketingAmount.MatchString(raw) {
			return p, app.Invalid("现金金额最多两位小数")
		}

		amount, err := decimal.NewFromString(raw)
		if err != nil {
			return p, app.Invalid("请填写有效金额")
		}

		p.AmountFen = amount.Shift(2).String()
	} else if p.Kind == enum.PrizePhysical {
		p.Quantity = raw
	} else {
		return p, app.Invalid("请选择现金或实物")
	}

	return p, nil
}
