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
	BatchID  string                   `json:"batch_id,omitempty"`
	TaskID   string                   `json:"task_id,omitempty"`
	Accounts map[enum.Platform]string `json:"accounts" binding:"required,min=1"`
}

func PublishingOptions(ctx context.Context, client *ent.Client, uid, day string, policy MarketingPolicy) ([]PublishingOption, error) {
	result, err := claimOptions(ctx, client, []string{uid}, day, policy, false)
	return result[uid], err
}

type publishingUse struct {
	ids     map[enum.Platform]string
	handles map[enum.Platform]string
}

func DistributionQuotaOptions(ctx context.Context, client *ent.Client, uid string, day string, limit int) ([]PublishingOption, error) {
	uses, err := distributionUses(ctx, client, day)
	if err != nil {
		return nil, err
	}

	result, err := optionsByUser(ctx, client, []string{uid}, uses, limit)
	return result[uid], err
}

func distributionUses(ctx context.Context, client *ent.Client, day string) ([]publishingUse, error) {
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

	return uses, nil
}

func creativeUses(ctx context.Context, client *ent.Client, day string) ([]publishingUse, error) {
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

	return uses, nil
}

func CreativePublishingOptions(ctx context.Context, client *ent.Client, uid, day string, policy MarketingPolicy) ([]PublishingOption, error) {
	result, err := claimOptions(ctx, client, []string{uid}, day, policy, true)
	return result[uid], err
}

func claimOptions(ctx context.Context, client *ent.Client, users []string, day string, policy MarketingPolicy, creative bool) (map[string][]PublishingOption, error) {
	loadOwn, loadOther := distributionUses, creativeUses
	limit := policy.DailyLimit
	mixedReason := "该发布账号今天已领创作任务，不能再领分发任务"
	if creative {
		loadOwn, loadOther = creativeUses, distributionUses
		limit = policy.CreativeLimit
		mixedReason = "该发布账号今天已领分发任务，不能再领创作任务"
	}

	own, err := loadOwn(ctx, client, day)
	if err != nil {
		return nil, err
	}

	options, err := optionsByUser(ctx, client, users, own, limit)
	if err != nil {
		return nil, err
	}

	var other []publishingUse
	if !policy.AllowMixedClaims {
		other, err = loadOther(ctx, client, day)
		if err != nil {
			return nil, err
		}
	}

	var cancellations CancellationHistory
	if policy.AccountCancelLimit > 0 {
		cancellations, err = LoadCancellations(ctx, client, day)
		if err != nil {
			return nil, err
		}
	}

	for _, rows := range options {
		for i := range rows {
			option := &rows[i]
			if policy.AccountCancelLimit > 0 && cancellations.count(option.Platform, option.AccountID, option.Handle) >= policy.AccountCancelLimit {
				option.DisabledReason = cancelClaimReason(policy.AccountCancelLimit)
				option.Remaining = 0
				continue
			}

			for _, use := range other {
				if use.matches(option.Platform, option.AccountID, option.Handle) {
					option.DisabledReason = mixedReason
					option.Remaining = 0
					break
				}
			}
		}
	}

	return options, nil
}

func checkClaimOptions(options []PublishingOption, choices map[enum.Platform]string, required []enum.Platform) error {
	for _, option := range options {
		if option.DisabledReason == "" {
			continue
		}

		if choices[option.Platform] == option.ID {
			return app.Conflict(option.DisabledReason)
		}

		if choices == nil && slices.Contains(required, option.Platform) && !coversPlatforms([]enum.Platform{option.Platform}, options) {
			return app.Conflict(option.DisabledReason)
		}
	}

	return nil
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
	if err := checkClaimOptions(options, choices, required); err != nil {
		return nil, nil, nil, err
	}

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
