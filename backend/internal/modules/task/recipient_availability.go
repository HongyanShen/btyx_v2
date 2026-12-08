package task

import (
	"context"

	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

type RecipientAvailability struct {
	Options      []PublishingOption
	CommonReason string
	DYReason     string
	XHSReason    string
}

func (s *Service) RecipientAvailability(ctx context.Context, ids []string) (map[string]RecipientAvailability, error) {
	policy, err := LoadMarketingPolicy(ctx, s.Client)
	if err != nil {
		return nil, err
	}

	day := s.Day()
	result := make(map[string]RecipientAvailability, len(ids))
	for _, id := range ids {
		state := RecipientAvailability{
			DYReason:  "缺少审核通过的抖音账号",
			XHSReason: "缺少审核通过的小红书账号",
		}
		if !policy.Online {
			state.CommonReason = "营销分发已下架"
		}

		result[id] = state
	}

	if len(ids) == 0 || !policy.Online {
		return result, nil
	}

	if !policy.AllowMixedClaims {
		creativeIDs, err := s.Client.CreativeWork.Query().Where(creativework.UserIDIn(ids...), creativework.BusinessDateEQ(day)).Unique(true).Select(creativework.FieldUserID).Strings(ctx)
		if err != nil {
			return nil, err
		}

		for _, id := range creativeIDs {
			state := result[id]
			state.CommonReason = "今天已领创作任务"
			result[id] = state
		}
	}

	options, err := distributionOptions(ctx, s.Client, ids, day, policy.DailyLimit)
	if err != nil {
		return nil, err
	}

	for uid, accounts := range options {
		state := result[uid]
		state.Options = accounts
		for _, account := range accounts {
			reason := &state.DYReason
			full := "抖音账号今日名额已满"
			if account.Platform == enum.PlatformXiaohongshu {
				reason = &state.XHSReason
				full = "小红书账号今日名额已满"
			}

			if account.Remaining > 0 {
				*reason = ""
			} else if *reason != "" {
				*reason = full
			}
		}

		result[uid] = state
	}

	return result, nil
}
