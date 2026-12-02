package task

import (
	"context"
	"slices"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

type PublishingOption struct {
	ID        string        `json:"id"`
	Platform  enum.Platform `json:"platform"`
	Handle    string        `json:"handle"`
	AccountID string        `json:"account_id"`
	Used      int           `json:"used"`
	Remaining int           `json:"remaining"`
}

type ClaimInput struct {
	Accounts map[enum.Platform]string `json:"accounts,omitempty"`
}

func PublishingOptions(ctx context.Context, client *ent.Client, uid, day string, limit int) ([]PublishingOption, error) {
	accounts, err := client.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid), distributionaccount.ReviewStatusEQ(enum.EnrollmentApproved)).Order(ent.Asc(distributionaccount.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, err
	}

	assignments, err := client.Assignment.Query().Where(assignment.UserIDEQ(uid), assignment.BusinessDateEQ(day), assignment.QuotaKeyNotNil()).Select(assignment.FieldPublishingAccounts, assignment.FieldPlatforms).All(ctx)
	if err != nil {
		return nil, err
	}

	used := make(map[enum.Platform]map[string]int)
	primary := make(map[enum.Platform]string)
	for _, account := range accounts {
		if primary[account.Platform] == "" {
			primary[account.Platform] = account.AccountID
		}
	}

	for _, row := range assignments {
		ids := row.PublishingAccounts
		if len(ids) == 0 {
			ids = make(map[enum.Platform]string)
			for _, platform := range row.Platforms {
				ids[platform] = primary[platform]
			}
		}

		for platform, id := range ids {
			if used[platform] == nil {
				used[platform] = make(map[string]int)
			}

			used[platform][id]++
		}
	}

	options := make([]PublishingOption, 0, len(accounts))
	for _, account := range accounts {
		count := used[account.Platform][account.AccountID]
		options = append(options, PublishingOption{
			ID:        account.ID,
			Platform:  account.Platform,
			Handle:    account.Handle,
			AccountID: account.AccountID,
			Used:      count,
			Remaining: max(0, limit-count),
		})
	}

	return options, nil
}

func choosePublishingAccounts(required []enum.Platform, options []PublishingOption, choices map[enum.Platform]string) ([]enum.Platform, map[enum.Platform]string, map[enum.Platform]string, error) {
	for platform := range choices {
		if !slices.Contains(required, platform) {
			return nil, nil, nil, app.Conflict("选择的账号平台与任务不符")
		}
	}

	ids := make(map[enum.Platform]string)
	handles := make(map[enum.Platform]string)
	var platforms []enum.Platform
	for _, platform := range required {
		var available []PublishingOption
		for _, option := range options {
			if option.Platform == platform && option.Remaining > 0 {
				available = append(available, option)
			}
		}

		chosen := choices[platform]
		if len(available) == 0 && chosen == "" {
			continue
		}

		if len(available) == 1 && chosen == "" {
			chosen = available[0].ID
		}

		index := slices.IndexFunc(available, func(option PublishingOption) bool { return option.ID == chosen })
		if index < 0 {
			return nil, nil, nil, app.Conflict("请为每个有剩余名额的平台选择可用的发布账号")
		}

		option := available[index]
		platforms = append(platforms, platform)
		ids[platform] = option.AccountID
		handles[platform] = option.Handle
	}

	if len(platforms) == 0 {
		return nil, nil, nil, app.Conflict("所需平台没有可用的发布账号或今日名额已满")
	}

	return platforms, ids, handles, nil
}
