package rewards

import (
	"context"
	"regexp"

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
		Videos:        1,
		FixedFen:      "100",
		HotThreshold:  1000,
		TopN:          10,
		Hot:           true,
		Volume:        true,
		Quality:       true,
		HotFen:        [3]string{"20000", "15000", "10000"},
		QualityFen:    [3]string{"15000", "12000", "10000"},
		TenFen:        "2000",
		ThirtyFen:     "8000",
	}
}

func Policy(ctx context.Context, db *ent.Client) (incentive.Rules, error) {
	row, err := db.RewardPolicy.Query().Where(rewardpolicy.ScopeEQ("marketing")).Only(ctx)
	if ent.IsNotFound(err) {
		return Defaults(), nil
	}

	if err != nil {
		return incentive.Rules{}, err
	}

	return row.Rules, nil
}

var fenPattern = regexp.MustCompile("^(0|[1-9][0-9]{0,17})$")

func SavePolicy(ctx context.Context, runtime *app.Runtime, actor string, r incentive.Rules) error {
	if r.Videos < 0 || r.TopN < 3 || r.TopN > 1000 || r.HotThreshold < 1 || r.BasisPoints < 0 || r.BasisPoints > 10000 {
		return app.Invalid("请检查条数、爆款门槛、比例与展示人数（3–1000）")
	}

	amounts := []string{r.InviteFen, r.EnrollmentFen, r.FixedFen, r.TenFen, r.ThirtyFen}
	amounts = append(amounts, r.HotFen[:]...)
	amounts = append(amounts, r.QualityFen[:]...)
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
