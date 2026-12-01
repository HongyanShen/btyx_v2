package enum

type CreativeRewardMode string

const (
	RewardDouyin      CreativeRewardMode = "dy"
	RewardXiaohongshu CreativeRewardMode = "xhs"
	RewardHighest     CreativeRewardMode = "highest"
)

func (CreativeRewardMode) Values() []string {
	return []string{string(RewardDouyin), string(RewardXiaohongshu), string(RewardHighest)}
}

func (mode CreativeRewardMode) Label() string {
	switch mode {
	case RewardDouyin:
		return "仅抖音核算奖励"
	case RewardXiaohongshu:
		return "仅小红书核算奖励"
	case RewardHighest:
		return "双平台取最高"
	}

	return ""
}
