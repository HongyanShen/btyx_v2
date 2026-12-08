package creative

import (
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

func TestCreativeCaptionChecksWholeRequiredTopicsAndMentions(t *testing.T) {
	required := "#新歌 @小白 #首发"
	err := validateCaption(required, "今晚 #新歌推荐 @小白兔 #首发")
	if err == nil || !strings.Contains(err.Error(), "#新歌") || !strings.Contains(err.Error(), "@小白") || strings.Contains(err.Error(), "#首发") {
		t.Fatalf("expected only the missing requirements, got %v", err)
	}

	if err := validateCaption(required, "今晚！#首发，#新歌！@小白。"); err != nil {
		t.Fatal(err)
	}
}

func TestAdjacentConfiguredTopics(t *testing.T) {
	if err := validateCaption("#新歌#首发 @小白", "今晚#首发#新歌@小白"); err != nil {
		t.Fatal(err)
	}
}

func TestDualPlatformRewardPaysOnlySelectedAward(t *testing.T) {
	tiers := []Tier{{
		Likes:     100,
		RewardFen: "3000",
	}, {
		Likes:     200,
		RewardFen: "5000",
	}}
	likes := map[enum.Platform]int{
		enum.Platform("dy"):  100,
		enum.Platform("xhs"): 200,
	}
	for mode, expected := range map[enum.CreativeRewardMode]string{
		"dy":      "3000",
		"xhs":     "5000",
		"highest": "5000",
	} {
		if amount := creativeAward(tiers, likes, mode, false); amount.String() != expected {
			t.Errorf("mode %s got %s want %s", mode, amount.String(), expected)
		}
	}
}
