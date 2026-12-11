package rewards

import (
	"encoding/json"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
)

func TestDefaultIncentiveThresholds(t *testing.T) {
	rules := Defaults()
	if rules.VolumeAward(30) != "8000" || rules.VolumeAward(29) != "2000" || rules.VolumeAward(9) != "0" {
		t.Fatal("接单奖励只取最高档")
	}
}

func TestPrizeValidationKeepsCashAndInventorySeparate(t *testing.T) {
	cash := incentive.Cash("123")
	gift := incentive.Prize{
		Kind:     enum.PrizePhysical,
		Name:     "帆布袋",
		Quantity: "2",
		Unit:     "件",
	}
	for _, p := range []incentive.Prize{cash, gift} {
		if err := validatePrize(p); err != nil {
			t.Fatal(err)
		}
	}

	cash.Unit = "件"
	gift.Quantity = "0.5"
	for _, p := range []incentive.Prize{cash, gift} {
		if err := validatePrize(p); err == nil {
			t.Fatal("错误数量或单位被接受", p)
		}
	}

	gift.Quantity = "2"
	gift.AmountFen = "100"
	if err := validatePrize(gift); err == nil {
		t.Fatal("实物不能同时产生现金奖励")
	}
}

func TestCustomCreatorRewardTiers(t *testing.T) {
	var rules incentive.Rules
	err := json.Unmarshal([]byte(`{
		"top_n": 10,
		"hot_prizes": [
			{"type":"cash","name":"金额","unit":"元","amount_fen":"400"},
			{"type":"cash","name":"金额","unit":"元","amount_fen":"300"},
			{"type":"cash","name":"金额","unit":"元","amount_fen":"200"},
			{"type":"physical","name":"纪念杯","unit":"个","quantity":"1"}
		],
		"volume_tiers": [
			{"threshold":10,"prize":{"type":"cash","name":"金额","unit":"元","amount_fen":"2000"}},
			{"threshold":30,"prize":{"type":"cash","name":"金额","unit":"元","amount_fen":"8000"}},
			{"threshold":50,"prize":{"type":"cash","name":"金额","unit":"元","amount_fen":"15000"}}
		]
	}`), &rules)
	if err != nil {
		t.Fatal(err)
	}

	rules = rules.WithLegacyPrizes()
	if rules.VolumeAward(49) != "8000" || rules.VolumeAward(50) != "15000" || rules.VolumeAward(100) != "15000" {
		t.Fatal("持续接单按新增门槛取最高档")
	}

	rows, err := ranking([]Candidate{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}, map[string]int{
		"a": 1,
		"b": 2,
		"c": 3,
		"d": 4,
	}, "hot", rules)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 4 || rows[3].Prize.Name != "纪念杯" || rows[3].AwardFen != "0" {
		t.Fatalf("第4名未发放配置的实物奖励：%+v", rows)
	}
}
