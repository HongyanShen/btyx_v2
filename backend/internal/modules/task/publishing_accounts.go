package task

import (
	"context"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

type PublishingOption struct {
	DisabledReason string        `json:"disabled_reason,omitempty"`
	Tags           []string      `json:"tags,omitempty"`
	ID             string        `json:"id"`
	Platform       enum.Platform `json:"platform"`
	Handle         string        `json:"handle"`
	AccountID      string        `json:"account_id"`
	Used           int           `json:"used"`
	Remaining      int           `json:"remaining"`
}

type PublishingSelection struct {
	Accounts map[enum.Platform]string `json:"accounts" binding:"required,min=1"`
}

type ClaimInput struct {
	GroupID  string                   `json:"group_id,omitempty"`
	Accounts map[enum.Platform]string `json:"accounts" binding:"required,min=1"`
}

func PublishingOptions(ctx context.Context, client *ent.Client, uid, day string, policy MarketingPolicy) ([]PublishingOption, error) {
	result, err := distributionOptions(ctx, client, []string{uid}, day, policy.DailyLimit)
	return result[uid], err
}

type publishingUse struct {
	ids     map[enum.Platform]string
	handles map[enum.Platform]string
}

func distributionOptions(ctx context.Context, client *ent.Client, users []string, day string, limit int) (map[string][]PublishingOption, error) {
	rows, err := client.Assignment.Query().
		Where(assignment.BusinessDateEQ(day), usesDistributionQuota()).
		Select(assignment.FieldPublishingAccounts, assignment.FieldPublishingHandles).
		All(ctx)
	if err != nil {
		return nil, err
	}

	uses := make([]publishingUse, 0, len(rows))
	for _, row := range rows {
		uses = append(uses, publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	return optionsByUser(ctx, client, users, uses, limit)
}

func CreativePublishingOptions(ctx context.Context, client *ent.Client, uid, day string, limit int) ([]PublishingOption, error) {
	rows, err := client.CreativeWork.Query().
		Where(creativework.BusinessDateEQ(day), creativework.StatusNEQ(enum.CreativeCancelled)).
		Select(creativework.FieldPublishingAccounts, creativework.FieldPublishingHandles).
		All(ctx)
	if err != nil {
		return nil, err
	}

	uses := make([]publishingUse, 0, len(rows))
	for _, row := range rows {
		uses = append(uses, publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	result, err := optionsByUser(ctx, client, []string{uid}, uses, limit)
	return result[uid], err
}

func optionsByUser(ctx context.Context, client *ent.Client, users []string, uses []publishingUse, limit int) (map[string][]PublishingOption, error) {
	accounts, err := client.DistributionAccount.Query().
		Where(distributionaccount.UserIDIn(users...), distributionaccount.ReviewStatusEQ(enum.EnrollmentApproved)).
		Order(ent.Asc(distributionaccount.FieldCreatedAt), ent.Asc(distributionaccount.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]PublishingOption, len(users))
	for _, account := range accounts {
		count := 0
		for _, use := range uses {
			id := use.ids[account.Platform]
			handle := use.handles[account.Platform]
			if id != "" && id == account.AccountID || handle != "" && strings.EqualFold(handle, account.Handle) {
				count++
			}
		}

		result[account.UserID] = append(result[account.UserID], PublishingOption{
			Tags:      account.Tags,
			ID:        account.ID,
			Platform:  account.Platform,
			Handle:    account.Handle,
			AccountID: account.AccountID,
			Used:      count,
			Remaining: max(0, limit-count),
		})
	}

	return result, nil
}

func ChoosePublishingAccounts(required []enum.Platform, options []PublishingOption, choices map[enum.Platform]string) ([]enum.Platform, map[enum.Platform]string, map[enum.Platform]string, error) {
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
		if len(available) == 0 {
			return nil, nil, nil, app.Conflict("任务要求的发布平台缺少可用账号或今日名额已满")
		}

		if len(available) == 1 && choices == nil {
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
