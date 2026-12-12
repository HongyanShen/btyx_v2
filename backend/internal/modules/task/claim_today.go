package task

import (
	"baituber.cn/yanxuan/v2/internal/domain/enrollmentstate"
	"baituber.cn/yanxuan/v2/internal/modules/agreement"
	"context"
	"errors"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/predicate"
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"entgo.io/ent/dialect/sql"
)

var errPoolCandidateChanged = errors.New("content pool candidate changed")

type DailyUsage struct {
	Distribution int
	Creative     int
}

func usesDistributionQuota() predicate.Assignment {
	return assignment.And(assignment.QuotaKeyNotNil(), assignment.MemberCancelledEQ(false))
}

// Claims and reissues must lock the recipient's user row before reading usage.
func LoadDailyUsage(ctx context.Context, client *ent.Client, userID, day string) (DailyUsage, error) {
	distribution, err := client.Assignment.Query().
		Where(assignment.UserIDEQ(userID), assignment.BusinessDateEQ(day), usesDistributionQuota()).
		Count(ctx)
	if err != nil {
		return DailyUsage{}, err
	}

	creative, err := client.CreativeWork.Query().
		Where(creativework.UserIDEQ(userID), creativework.BusinessDateEQ(day), creativework.StatusNEQ(enum.CreativeCancelled)).
		Count(ctx)
	if err != nil {
		return DailyUsage{}, err
	}

	return DailyUsage{
		Distribution: distribution,
		Creative:     creative,
	}, nil
}

func (usage DailyUsage) DistributionSlot(userID, day string, policy MarketingPolicy) (string, error) {
	if !policy.AllowMixedClaims && usage.Creative > 0 {
		return "", app.Conflict("今天已领创作任务，不能再领分发任务")
	}

	if usage.Distribution >= policy.DailyLimit {
		return "", app.Conflict("今天已领取或被指派任务，名额已满")
	}

	if usage.Distribution == 0 {
		return userID + ":" + day, nil
	}

	return userID + ":" + day + ":" + app.NewID(), nil
}

func (s *Service) TodayAvailability(ctx context.Context) (TodayAvailabilityDTO, error) {
	return s.UserTodayAvailability(ctx, "")
}

func (s *Service) UserTodayAvailability(ctx context.Context, userID string) (TodayAvailabilityDTO, error) {
	return s.TodayGroupPage(ctx, userID, GroupQuery{})
}

func (s *Service) TodayGroupPage(ctx context.Context, userID string, query GroupQuery) (TodayAvailabilityDTO, error) {
	if query.PreviewFileID != "" && query.ID == "" {
		return TodayAvailabilityDTO{}, app.Invalid("请选择要预览的任务")
	}

	policy, err := LoadMarketingPolicy(ctx, s.Client)
	if err != nil {
		return TodayAvailabilityDTO{}, err
	}

	result := TodayAvailabilityDTO{
		AccountLimit:     policy.AccountLimit,
		AllowMixedClaims: policy.AllowMixedClaims,
		DailyLimit:       policy.DailyLimit,
		CreativeLimit:    policy.CreativeLimit,
		CreativeOnline:   policy.CreativeOnline,
		PriceFen:         policy.PriceFen.String(),
		SettlementLabel:  policy.Schedule.SettlementLabel(),
	}
	day := s.Day()
	if userID != "" {
		usage, err := LoadDailyUsage(ctx, s.Client, userID, day)
		if err != nil {
			return TodayAvailabilityDTO{}, err
		}

		options, err := PublishingOptions(ctx, s.Client, userID, day, policy)
		if err != nil {
			return TodayAvailabilityDTO{}, err
		}

		result.AccountOptions = options
		if len(options) > 0 {
			result.DailyLimit = usage.Distribution
			remaining := make(map[enum.Platform]int)
			for _, option := range options {
				remaining[option.Platform] += option.Remaining
			}

			result.DailyLimit += max(remaining[enum.PlatformDouyin], remaining[enum.PlatformXiaohongshu])
		}

		result.Used = usage.Distribution
		result.ClaimedCreativeToday = usage.Creative > 0
	}

	if !policy.Online {
		return result, nil
	}

	canViewDetails, err := enrollmentstate.CanViewTaskDetails(ctx, s.Client, userID)
	if err != nil {
		return result, err
	}

	var previewAllowed bool
	if canViewDetails {
		_, eligibilityErr := agreement.ReadEligibleEnrollment(ctx, s.Client, userID)
		if eligibilityErr == nil {
			previewAllowed = true
		} else {
			var problem *app.Error
			if !errors.As(eligibilityErr, &problem) || (problem.Status != 403 && problem.Status != 409) {
				return result, eligibilityErr
			}
		}
	}

	cancelled, err := cancelledAccounts(ctx, s.Client, userID, policy.ReclaimSame)
	if err != nil {
		return result, err
	}

	if query.IncludeHome && userID != "" && (query.BatchCards || previewAllowed || !canViewDetails) {
		result.HomeGroups, result.HomeCursor, err = s.distributionGroups(ctx, result.AccountOptions, GroupQuery{
			Paged:         true,
			After:         query.HomeAfter,
			home:          true,
			BatchCards:    query.BatchCards,
			claimableOnly: previewAllowed && !query.BatchCards,
		}, previewAllowed, policy, cancelled)
		if err != nil {
			return result, err
		}

		if !canViewDetails {
			redactGroups(result.HomeGroups)
		}

		if query.HomeAfter != "" {
			return result, nil
		}
	}

	batchPreview := query.ID != "" && query.BatchID != "" && query.PreviewFileID == ""
	if batchPreview {
		query.BatchCards = true
	}

	result.Groups, result.NextGroupCursor, err = s.distributionGroups(ctx, result.AccountOptions, query, previewAllowed, policy, cancelled)
	if err != nil {
		return result, err
	}

	if !canViewDetails {
		redactGroups(result.Groups)
	}

	if query.PreviewFileID != "" && previewAllowed && len(result.Groups) == 1 {
		return result, s.loadCardVideo(ctx, &result.Groups[0], query.PreviewFileID)
	}

	if query.ID != "" && len(result.Groups) == 1 {
		for i, option := range result.AccountOptions {
			if !batchPreview && option.Remaining > 0 && len(usableOptions([]PublishingOption{option}, cancelled[query.ID], nil)) == 0 {
				result.AccountOptions[i].Remaining = 0
				result.AccountOptions[i].DisabledReason = "该发布账号不能重领已放弃的素材"
			}
		}

		card := result.Groups[0]
		result.HasContent = card.Remaining > 0 && card.UnavailableReason == "" && coversPlatforms(card.Platforms, result.AccountOptions)
		return result, nil
	}

	if len(result.AccountOptions) > 0 {
		candidate, err := bestUnallocatedVersion(ctx, s.Client, day, userID, policy.ReclaimSame, result.AccountOptions)
		if err != nil {
			if appErr, ok := err.(*app.Error); ok && appErr.Status == 409 {
				result.ClaimUnavailableReason = appErr.Error()
				return result, nil
			}

			return result, err
		}

		if canViewDetails {
			result.NextPlatforms = candidate.Platforms
			if previewAllowed {
				result.RecommendedGroupID = candidate.TaskID

				result.RecommendedTitle = candidate.Title
				result.RecommendedPriceFen = policy.AllocationPrice(candidate.PriceFen).String()
			}
		}

		result.HasContent = true
		return result, nil
	}

	if userID != "" {
		return result, nil
	}

	available, err := unallocatedVersions(s.Client, day).Exist(ctx)
	result.HasContent = available
	return result, err
}

func redactGroups(groups []DistributionGroup) {
	for i, group := range groups {
		groups[i] = DistributionGroup{
			ListedAt:  group.ListedAt,
			Redacted:  true,
			BatchID:   group.BatchID,
			ID:        group.ID,
			Title:     MaskTaskTitle(group.Title),
			PriceFen:  group.PriceFen,
			Platforms: group.Platforms,
			MediaType: group.MediaType,
			Remaining: group.Remaining,
			Deadline:  group.Deadline,
		}
	}
}

func (s *Service) ClaimToday(ctx context.Context, userID, key string) (AssignmentDTO, error) {
	for {
		assigned, err := s.assign(ctx, userID, userID, "", key, enum.SourceClaim, nil)
		if !errors.Is(err, errPoolCandidateChanged) {
			return assigned, err
		}

		// Each attempt locks at most one task. Rank again after another
		// transaction assigns it or changes the version we matched against.
		if err := ctx.Err(); err != nil {
			return AssignmentDTO{}, err
		}
	}
}

func (s *Service) ClaimTodayAccounts(ctx context.Context, userID, key string, input ClaimInput) (AssignmentDTO, error) {
	if input.BatchID != "" {
		if input.TaskID != "" {
			return AssignmentDTO{}, app.Invalid("批次领取不能指定单条素材")
		}

		for {
			id, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (string, error) {
				return s.allocate(ctx, tx, userID, userID, "", key, enum.SourceClaim, input.Accounts, userID, input.BatchID)
			})
			if errors.Is(err, errPoolCandidateChanged) && ctx.Err() == nil {
				continue
			}

			if err != nil {
				return AssignmentDTO{}, err
			}

			return s.Assignment(ctx, userID, id)
		}
	}

	if input.TaskID == "" {
		return AssignmentDTO{}, app.Invalid("请选择具体素材")
	}

	return s.assign(ctx, userID, userID, input.TaskID, key, enum.SourceClaim, input.Accounts)
}

func unallocatedVersions(client *ent.Client, day string) *ent.TaskVersionQuery {
	return client.TaskVersion.Query().
		Where(
			taskversion.Or(taskversion.DeadlineEQ(""), taskversion.DeadlineGTE(day)),
			func(version *sql.Selector) {
				currentTask := sql.Table(task.Table)
				active := sql.Select(currentTask.C(task.FieldID)).
					From(currentTask).
					Where(sql.And(
						sql.ColumnsEQ(currentTask.C(task.FieldCurrentVersionID), version.C(taskversion.FieldID)),
						sql.EQ(currentTask.C(task.FieldOnline), true),
					))

				mixin.NotDeleted(active)

				allocation := sql.Table(assignment.Table)
				taken := sql.Select(allocation.C(assignment.FieldID)).
					From(allocation).
					Where(sql.ColumnsEQ(allocation.C(assignment.FieldAllocationKey), version.C(taskversion.FieldTaskID)))

				version.Where(sql.And(sql.Exists(active), sql.Not(sql.Exists(taken))))
			},
		)
}

func cancelledAccounts(ctx context.Context, client *ent.Client, uid string, reclaim bool) (map[string][]publishingUse, error) {
	result := make(map[string][]publishingUse)
	if reclaim || uid == "" {
		return result, nil
	}

	rows, err := client.Assignment.Query().Where(assignment.UserIDEQ(uid), assignment.MemberCancelledEQ(true)).
		Select(assignment.FieldTaskID, assignment.FieldPublishingAccounts, assignment.FieldPublishingHandles).All(ctx)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		result[row.TaskID] = append(result[row.TaskID], publishingUse{row.PublishingAccounts, row.PublishingHandles})
	}

	return result, nil
}

func usableOptions(options []PublishingOption, previous []publishingUse, choices map[enum.Platform]string) []PublishingOption {
	var available []PublishingOption
	for _, option := range options {
		if option.Remaining == 0 || choices != nil && choices[option.Platform] != option.ID {
			continue
		}

		blocked := slices.ContainsFunc(previous, func(use publishingUse) bool {
			id, handle := use.ids[option.Platform], use.handles[option.Platform]
			return id == "" && handle == "" || id != "" && id == option.AccountID || handle != "" && strings.EqualFold(handle, option.Handle)
		})
		if !blocked {
			available = append(available, option)
		}
	}

	return available
}

func coversPlatforms(required []enum.Platform, options []PublishingOption) bool {
	for _, platform := range required {
		if !slices.ContainsFunc(options, func(option PublishingOption) bool { return option.Platform == platform && option.Remaining > 0 }) {
			return false
		}
	}

	return true
}

func firstBatchVersion(ctx context.Context, client *ent.Client, batch, day, uid string, reclaim bool, options []PublishingOption) (*ent.TaskVersion, error) {
	tasks, err := client.Task.Query().Where(task.DistributionGroupEQ(batch), task.OnlineEQ(true)).Order(ent.Asc(task.FieldDisplayNumber, task.FieldCreatedAt, task.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(tasks))
	for _, item := range tasks {
		ids = append(ids, item.CurrentVersionID)
	}

	versions, err := unallocatedVersions(client, day).Where(taskversion.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}

	available := make(map[string]*ent.TaskVersion, len(versions))
	for _, v := range versions {
		available[v.ID] = v
	}

	cancelled, err := cancelledAccounts(ctx, client, uid, reclaim)
	if err != nil {
		return nil, err
	}

	for _, item := range tasks {
		v := available[item.CurrentVersionID]
		if v != nil && coversPlatforms(v.Platforms, usableOptions(options, cancelled[item.ID], nil)) {
			return v, nil
		}
	}

	return nil, app.Conflict("本批次已无符合所选账号的可领取任务")
}

func bestUnallocatedVersion(ctx context.Context, client *ent.Client, day, uid string, reclaim bool, options []PublishingOption) (*ent.TaskVersion, error) {
	cancelled, err := cancelledAccounts(ctx, client, uid, reclaim)
	if err != nil {
		return nil, err
	}

	versions, err := unallocatedVersions(client, day).
		Order(ent.Asc(taskversion.FieldCreatedAt), ent.Asc(taskversion.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	if len(versions) == 0 {
		return nil, app.Conflict("暂无可领取任务")
	}

	var best *ent.TaskVersion
	bestScore := -1
	for _, version := range versions {
		available := usableOptions(options, cancelled[version.TaskID], nil)
		if !coversPlatforms(version.Platforms, available) {
			continue
		}

		score := 0
		for _, tag := range version.Tags {
			if slices.ContainsFunc(available, func(option PublishingOption) bool {
				return option.Remaining > 0 && slices.Contains(version.Platforms, option.Platform) && slices.Contains(option.Tags, tag)
			}) {
				score++
			}
		}

		if score > bestScore || (score > 0 && score == bestScore) {
			best, bestScore = version, score
		}
	}

	if best == nil {
		for _, version := range versions {
			if err := checkClaimOptions(options, nil, version.Platforms); err != nil {
				return nil, err
			}
		}

		return nil, app.Conflict("暂无与你可用发布账号匹配的任务")
	}

	return best, nil
}
