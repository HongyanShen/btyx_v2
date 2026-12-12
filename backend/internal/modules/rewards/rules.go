package rewards

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/rewardpolicy"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func Defaults() incentive.Rules {
	return incentive.Rules{
		InviteFen:     "0",
		EnrollmentFen: "100",
		FirstOrderFen: "100",
		TopN:          10,
		Hot:           true,
		Volume:        true,
		Quality:       true,
		HotPrizes:     make([]incentive.Prize, 3),
		QualityPrizes: make([]incentive.Prize, 3),
		HotFen:        [3]string{"20000", "15000", "10000"},
		QualityFen:    [3]string{"15000", "12000", "10000"},
		TenFen:        "2000",
		ThirtyFen:     "8000",
	}
}

func Policy(ctx context.Context, db *ent.Client) (incentive.Rules, error) {
	row, err := db.RewardPolicy.Query().Where(rewardpolicy.ScopeEQ("marketing")).Only(ctx)
	if ent.IsNotFound(err) {
		return Defaults().WithLegacyPrizes(), nil
	}

	if err != nil {
		return incentive.Rules{}, err
	}

	return row.Rules.WithLegacyPrizes(), nil
}

var fenPattern = regexp.MustCompile("^(0|[1-9][0-9]{0,17})$")

func SavePolicy(ctx context.Context, runtime *app.Runtime, actor string, r incentive.Rules) error {
	if r.TopN < 3 || r.TopN > 1000 {
		return app.Invalid("榜单展示人数须为 3–1000 人")
	}

	r = r.WithLegacyPrizes()
	for _, name := range []string{r.HotName, r.QualityName, r.VolumeName} {
		if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 32 {
			return app.Invalid("激励名称限 1–32 字")
		}
	}

	for _, description := range []string{r.HotDescription, r.QualityDescription, r.VolumeDescription} {
		if utf8.RuneCountInString(description) > 1000 {
			return app.Invalid("激励详情说明最多1000字")
		}
	}

	if err := validateTiers(r); err != nil {
		return err
	}

	sort.Slice(r.VolumeTiers, func(i, j int) bool {
		return r.VolumeTiers[i].Threshold < r.VolumeTiers[j].Threshold
	})
	for i := range r.HotFen {
		r.HotFen[i] = "0"
		r.QualityFen[i] = "0"
		if i < len(r.HotPrizes) {
			r.HotFen[i] = r.HotPrizes[i].CashFen()
		}

		if i < len(r.QualityPrizes) {
			r.QualityFen[i] = r.QualityPrizes[i].CashFen()
		}
	}

	r.TenPrize = r.VolumePrize(10)
	r.ThirtyPrize = r.VolumePrize(30)
	r.TenFen = r.TenPrize.CashFen()
	r.ThirtyFen = r.ThirtyPrize.CashFen()
	amounts := []string{r.InviteFen, r.EnrollmentFen, r.FirstOrderFen}
	for _, v := range amounts {
		if !fenPattern.MatchString(v) {
			return app.Invalid("奖励须为非负金额，最多两位小数")
		}
	}

	_, err := app.Transaction(ctx, runtime, func(tx *ent.Tx) (bool, error) {
		err := tx.RewardPolicy.Create().SetScope("marketing").SetRules(r).OnConflictColumns(rewardpolicy.FieldScope).UpdateRules().Exec(ctx)
		if err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditMarketingSettings, "marketing", "更新邀请与创作者激励规则")
	})
	return err
}

func validateTiers(r incentive.Rules) error {
	if len(r.HotPrizes) == 0 || len(r.QualityPrizes) == 0 || len(r.VolumeTiers) == 0 {
		return app.Invalid("每种创作者激励至少设置一个奖励档位")
	}

	if len(r.HotPrizes) > r.TopN || len(r.QualityPrizes) > r.TopN {
		return app.Invalid("名次奖励档数不能超过榜单展示人数")
	}

	for _, prizes := range [][]incentive.Prize{r.HotPrizes, r.QualityPrizes} {
		for _, prize := range prizes {
			if err := validatePrize(prize); err != nil {
				return err
			}
		}
	}

	thresholds := make(map[int]bool, len(r.VolumeTiers))
	for _, tier := range r.VolumeTiers {
		if tier.Threshold <= 0 || thresholds[tier.Threshold] {
			return app.Invalid("接单档位门槛须为不重复的正整数")
		}

		thresholds[tier.Threshold] = true
		if err := validatePrize(tier.Prize); err != nil {
			return err
		}
	}

	return nil
}

func validatePrize(p incentive.Prize) error {
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Unit) == "" || utf8.RuneCountInString(p.Name) > 32 || utf8.RuneCountInString(p.Unit) > 10 {
		return app.Invalid("请填写奖励名称（最多32字）和单位（最多10字）")
	}

	switch p.Kind {
	case enum.PrizeCash:
		if p.Unit != "元" || !fenPattern.MatchString(p.AmountFen) || p.Quantity != "" {
			return app.Invalid("现金单位须为元，金额最多两位小数")
		}
	case enum.PrizePhysical:
		if !fenPattern.MatchString(p.Quantity) || p.Quantity == "0" || p.AmountFen != "" {
			return app.Invalid("实物数量须为正整数")
		}
	default:
		return app.Invalid("请选择现金或实物")
	}

	return nil
}
