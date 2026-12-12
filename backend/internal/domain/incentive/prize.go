package incentive

import (
	"slices"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"github.com/shopspring/decimal"
)

type Prize struct {
	Kind      enum.PrizeKind `json:"type,omitempty"`
	Name      string         `json:"name,omitempty"`
	AmountFen string         `json:"amount_fen,omitempty"`
	Quantity  string         `json:"quantity,omitempty"`
	Unit      string         `json:"unit,omitempty"`
}

func Cash(fen string) Prize {
	return Prize{
		Kind:      enum.PrizeCash,
		Name:      "金额",
		AmountFen: fen,
		Unit:      "元",
	}
}

func (p Prize) Value() string {
	if p.Kind == enum.PrizePhysical {
		return p.Quantity
	}

	fen, err := decimal.NewFromString(p.AmountFen)
	if err != nil {
		return ""
	}

	return fen.Shift(-2).StringFixed(2)
}

func (p Prize) CashFen() string {
	if p.Kind == enum.PrizeCash {
		return p.AmountFen
	}

	return "0"
}

func (p Prize) Label() string {
	if p.Kind == "" || (p.Kind == enum.PrizeCash && p.AmountFen == "0") {
		return "—"
	}

	return p.Name + " " + p.Value() + " " + p.Unit
}

func (r Rules) WithLegacyPrizes() Rules {
	if r.HotDescription == "" {
		r.HotDescription = "运营根据当月作品表现指定入选创作者和名次。"
	}

	if r.QualityDescription == "" {
		r.QualityDescription = "运营根据当月内容质量指定入选创作者和名次。"
	}

	if r.VolumeDescription == "" {
		r.VolumeDescription = "分发和创作任务均计入当月有效完成数。跨平台只计一条，每人领取当月达到的最高档。"
	}

	if r.HotName == "" {
		r.HotName = "月度爆款创作者"
	}

	if r.VolumeName == "" {
		r.VolumeName = "持续接单激励"
	}

	if r.QualityName == "" {
		r.QualityName = "优质内容创作者"
	}

	r.HotPrizes = rankPrizes(r.HotPrizes, r.HotFen)
	r.QualityPrizes = rankPrizes(r.QualityPrizes, r.QualityFen)
	r.TenPrize = legacyPrize(r.TenPrize, r.TenFen)
	r.ThirtyPrize = legacyPrize(r.ThirtyPrize, r.ThirtyFen)
	r.VolumeTiers = slices.Clone(r.volumeTiers())
	return r
}

func rankPrizes(prizes []Prize, amounts [3]string) []Prize {
	if prizes == nil {
		prizes = make([]Prize, len(amounts))
	} else {
		prizes = slices.Clone(prizes)
	}

	for i := range min(len(prizes), len(amounts)) {
		prizes[i] = legacyPrize(prizes[i], amounts[i])
	}

	return prizes
}

func legacyPrize(prize Prize, amount string) Prize {
	if prize.Kind != "" {
		return prize
	}

	return Cash(amount)
}

func (r Rules) volumeTiers() []VolumeTier {
	if r.VolumeTiers != nil {
		return r.VolumeTiers
	}

	return []VolumeTier{
		{
			Threshold: 10,
			Prize:     legacyPrize(r.TenPrize, r.TenFen),
		},
		{
			Threshold: 30,
			Prize:     legacyPrize(r.ThirtyPrize, r.ThirtyFen),
		},
	}
}

func (r Rules) VolumePrize(n int) Prize {
	var award Prize
	highest := 0
	for _, tier := range r.volumeTiers() {
		if tier.Threshold <= n && tier.Threshold > highest {
			highest = tier.Threshold
			award = tier.Prize
		}
	}

	return award
}

func (r Rank) DisplayPrize() Prize {
	if r.Prize.Kind == "" {
		return Cash(r.AwardFen)
	}

	return r.Prize
}
