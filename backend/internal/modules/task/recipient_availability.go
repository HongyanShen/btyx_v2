package task

import (
	"context"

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

	options, err := claimOptions(ctx, s.Client, ids, day, policy, false)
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
				if account.DisabledReason != "" {
					*reason = account.DisabledReason
				}
			}
		}

		result[uid] = state
	}

	return result, nil
}
