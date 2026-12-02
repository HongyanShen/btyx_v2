package task

import (
	"context"
	"errors"
	"slices"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/assignment"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/schema/mixin"
	"baituber.cn/yanxuan/v2/ent/task"
	"baituber.cn/yanxuan/v2/ent/taskversion"
	"baituber.cn/yanxuan/v2/ent/userenrollment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"entgo.io/ent/dialect/sql"
)

var errPoolCandidateChanged = errors.New("content pool candidate changed")

type DailyUsage struct {
	Distribution int
	Creative     int
}

// Claims and reissues must lock the recipient's user row before reading usage.
func LoadDailyUsage(ctx context.Context, client *ent.Client, userID, day string) (DailyUsage, error) {
	distribution, err := client.Assignment.Query().
		Where(assignment.UserIDEQ(userID), assignment.BusinessDateEQ(day), assignment.QuotaKeyNotNil()).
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

		options, err := PublishingOptions(ctx, s.Client, userID, day, policy.DailyLimit)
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

	if len(result.AccountOptions) > 0 {
		enrollment, err := s.Client.UserEnrollment.Query().Where(userenrollment.UserIDEQ(userID), userenrollment.IsCurrentEQ(true)).Only(ctx)
		if err != nil {
			return result, app.WrapMissing(err)
		}

		candidate, err := bestUnallocatedVersion(ctx, s.Client, day, userID, policy.ReclaimSame, enrollment.Tags, true, result.AccountOptions)
		if err != nil {
			if appErr, ok := err.(*app.Error); ok && appErr.Status == 409 {
				return result, nil
			}

			return result, err
		}

		result.NextPlatforms = candidate.Platforms
		result.HasContent = true
		return result, nil
	}

	available, err := availableToMember(s.Client, day, userID, policy.ReclaimSame).Exist(ctx)
	result.HasContent = available
	return result, err
}

func (s *Service) ClaimToday(ctx context.Context, userID, key string) (AssignmentDTO, error) {
	return s.ClaimTodayAccounts(ctx, userID, key, ClaimInput{})
}

func (s *Service) ClaimTodayAccounts(ctx context.Context, userID, key string, input ClaimInput) (AssignmentDTO, error) {
	for {
		assigned, err := s.assign(ctx, userID, userID, "", key, enum.SourceClaim, input.Accounts)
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

func availableToMember(client *ent.Client, day, uid string, reclaim bool) *ent.TaskVersionQuery {
	query := unallocatedVersions(client, day)
	if reclaim || uid == "" {
		return query
	}

	return query.Where(func(version *sql.Selector) {
		previous := sql.Table(assignment.Table)
		cancelled := sql.Select(previous.C(assignment.FieldID)).From(previous).Where(sql.And(
			sql.ColumnsEQ(previous.C(assignment.FieldTaskID), version.C(taskversion.FieldTaskID)),
			sql.EQ(previous.C(assignment.FieldUserID), uid),
			sql.EQ(previous.C(assignment.FieldMemberCancelled), true),
		))
		version.Where(sql.Not(sql.Exists(cancelled)))
	})
}

func bestUnallocatedVersion(ctx context.Context, client *ent.Client, day, uid string, reclaim bool, tags []string, accountQuota bool, options []PublishingOption) (*ent.TaskVersion, error) {
	versions, err := availableToMember(client, day, uid, reclaim).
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
		if accountQuota && !slices.ContainsFunc(options, func(opt PublishingOption) bool {
			return opt.Remaining > 0 && slices.Contains(version.Platforms, opt.Platform)
		}) {
			continue
		}

		score := 0
		for _, tag := range version.Tags {
			if slices.Contains(tags, tag) {
				score++
			}
		}

		if score > bestScore || (score > 0 && score == bestScore) {
			best, bestScore = version, score
		}
	}

	if best == nil {
		return nil, app.Conflict("暂无与你可用发布账号匹配的任务")
	}

	return best, nil
}
