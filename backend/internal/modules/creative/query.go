package creative

import (
	"context"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/auditevent"
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/ent/creativetask"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/internal/domain/enrollmentstate"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/listfilter"
)

func (s *Service) Tasks(ctx context.Context, active bool) ([]TaskDTO, error) {
	return s.filteredTasks(ctx, active, listfilter.Set{}, listfilter.Set{})
}

func (s *Service) TasksForList(ctx context.Context, project, id listfilter.Set) ([]TaskDTO, error) {
	return s.filteredTasks(ctx, false, project, id)
}

func (s *Service) filteredTasks(ctx context.Context, active bool, project, id listfilter.Set) ([]TaskDTO, error) {
	query := s.Client.CreativeTask.Query()
	if project.Exclude {
		query.Where(creativetask.ProjectNotIn(project.Values...))
	} else if len(project.Values) > 0 {
		query.Where(creativetask.ProjectIn(project.Values...))
	}

	if id.Exclude {
		query.Where(creativetask.IDNotIn(id.Values...))
	} else if len(id.Values) > 0 {
		query.Where(creativetask.IDIn(id.Values...))
	}

	if active {
		now := s.Now()
		query.Where(creativetask.OnlineEQ(true), creativetask.StartsAtLTE(now), creativetask.EndsAtGT(now))
	}

	rows, err := query.Order(ent.Desc(creativetask.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]TaskDTO, 0, len(rows))
	for _, r := range rows {
		dto, err := taskDTO(ctx, s.Client, r)
		if err != nil {
			return nil, err
		}

		out = append(out, dto)
	}

	return out, nil
}

func (s *Service) Works(ctx context.Context, userID string) ([]WorkDTO, error) {
	query := s.Client.CreativeWork.Query()
	if userID != "" {
		query.Where(creativework.UserIDEQ(userID))
	}

	return s.listWorks(ctx, query)
}

func (s *Service) WorksForTask(ctx context.Context, taskID string) ([]WorkDTO, error) {
	return s.listWorks(ctx, s.Client.CreativeWork.Query().Where(creativework.TaskIDEQ(taskID)))
}

func (s *Service) WorksByIDs(ctx context.Context, ids []string) ([]WorkDTO, error) {
	return s.listWorks(ctx, s.Client.CreativeWork.Query().Where(creativework.IDIn(ids...)))
}

func (s *Service) listWorks(ctx context.Context, query *ent.CreativeWorkQuery) ([]WorkDTO, error) {
	rows, err := query.Order(ent.Desc(creativework.FieldCreatedAt)).All(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]WorkDTO, 0, len(rows))
	for _, r := range rows {
		t, err := s.Client.CreativeTask.Get(ctx, r.TaskID)
		if err != nil {
			return nil, err
		}

		td, err := taskDTO(ctx, s.Client, t)
		if err != nil {
			return nil, err
		}

		td.CreationFen = workCreationFee(t, r).String()
		w := WorkDTO{
			publishingAccounts: r.PublishingAccounts,
			PublishingHandles:  r.PublishingHandles,
			CanCancel:          r.Status != enum.CreativeCancelled,
			ID:                 r.ID,
			UserID:             r.UserID,
			Task:               td,
			BusinessDate:       r.BusinessDate,
			Status:             r.Status,
			Revision:           r.Revision,
			CopyText:           r.CopyText,
			Files:              r.Files,
			Reason:             r.Reason,
		}
		links, err := s.Client.CreativeLink.Query().
			Where(creativelink.WorkIDEQ(r.ID)).
			Order(ent.Asc(creativelink.FieldPlatform)).
			All(ctx)
		if err != nil {
			return nil, err
		}

		for _, link := range links {
			w.Links = append(w.Links, Link{
				ID:              link.ID,
				ReviewStatus:    link.ReviewStatus,
				ReviewReason:    link.ReviewReason,
				Visibility:      link.Visibility,
				CheckedAt:       link.GuestCheckedAt,
				Handle:          r.PublishingHandles[link.Platform],
				ExceptionAt:     link.ExceptionAt,
				AuthorAccountID: link.AuthorAccountID,
				PublishedLink: PublishedLink{
					Revision: link.ReviewRevision,
					Platform: link.Platform,
					URL:      link.URL,
				},
				Likes: link.Likes,
			})
		}

		earnings, err := s.Client.CreativeEarning.Query().
			Where(creativeearning.WorkIDEQ(r.ID)).
			Order(ent.Asc(creativeearning.FieldCreatedAt)).
			All(ctx)
		if err != nil {
			return nil, err
		}

		for _, e := range earnings {
			if e.BatchID != "" || e.SettlementRejection != "" {
				w.CanCancel = false
			}

			w.Earnings = append(w.Earnings, Earning{
				Rejection:   e.SettlementRejection,
				AmountFen:   e.AmountFen.String(),
				LikesReward: e.LikesReward,
				EligibleAt:  e.EligibleAt,
				BatchID:     e.BatchID,
			})
		}

		out = append(out, w)
	}

	return out, nil
}

func (s *Service) Catalog(ctx context.Context, uid string) (Catalog, error) {
	policy, err := task.LoadMarketingPolicy(ctx, s.Client)
	if err != nil {
		return Catalog{}, err
	}

	out := Catalog{
		AppealDays:             policy.AppealDays,
		SettlementExceptionTip: policy.SettlementExceptionTip,
		AllowMixedClaims:       policy.AllowMixedClaims,
		Online:                 policy.CreativeOnline,
		Limit:                  policy.CreativeLimit,
		Tasks:                  []TaskDTO{},
	}
	if uid != "" {
		out.Mine, err = s.Works(ctx, uid)
		if err != nil {
			return Catalog{}, err
		}
	}

	usage, err := task.LoadDailyUsage(ctx, s.Client, uid, s.Day())
	if err != nil {
		return Catalog{}, err
	}

	if len(out.Mine) > 0 {
		history, err := task.LoadCancellations(ctx, s.Client, s.Day())
		if err != nil {
			return Catalog{}, err
		}

		for i := range out.Mine {
			work := &out.Mine[i]
			work.CanCancel = work.CanCancel && policy.AccountCancelLimit > 0
			if work.CanCancel {
				work.CancelWarning = history.Warning(policy.AccountCancelLimit, work.publishingAccounts, work.PublishingHandles)
			}
		}
	}

	out.AccountOptions, err = task.CreativePublishingOptions(ctx, s.Client, uid, s.Day(), policy)
	if err != nil {
		return Catalog{}, err
	}

	out.AccountOptions, err = task.DisplayOptions(ctx, s.Client, uid, out.AccountOptions)
	if err != nil {
		return Catalog{}, err
	}

	out.Used = usage.Creative
	out.ClaimedDistributionToday = usage.Distribution > 0

	if out.Online {
		out.Tasks, err = s.Tasks(ctx, true)
		if err != nil {
			return Catalog{}, err
		}

		if err := s.setListingTimes(ctx, out.Tasks); err != nil {
			return Catalog{}, err
		}

		for i := range out.Tasks {
			item := &out.Tasks[i]
			item.AccountOptions = optionsForWork(item.ID, out.AccountOptions, out.Mine, policy.ReclaimSame)
		}
	}

	canViewDetails, err := enrollmentstate.CanViewTaskDetails(ctx, s.Client, uid)
	if err != nil {
		return Catalog{}, err
	}

	if !canViewDetails {
		for i, t := range out.Tasks {
			out.Tasks[i] = privateTask(t)
		}

		for i, work := range out.Mine {
			out.Mine[i] = WorkDTO{
				ID:     work.ID,
				Status: work.Status,
				Task:   privateTask(work.Task),
			}
		}
	}

	return out, err
}

func (s *Service) setListingTimes(ctx context.Context, tasks []TaskDTO) error {
	byID := make(map[string]*TaskDTO, len(tasks))
	ids := make([]string, 0, len(tasks))
	for i := range tasks {
		item := &tasks[i]
		ids = append(ids, item.ID)
		byID[item.ID] = item
		if item.StartsAt.After(item.ListedAt) {
			item.ListedAt = item.StartsAt
		}
	}

	if len(ids) == 0 {
		return nil
	}

	events, err := s.Client.AuditEvent.Query().
		Where(auditevent.ActionEQ(enum.AuditCreativeVisibility), auditevent.ReferenceIDIn(ids...)).
		Select(auditevent.FieldReferenceID, auditevent.FieldCreatedAt).
		All(ctx)
	if err != nil {
		return err
	}

	for _, event := range events {
		item := byID[event.ReferenceID]
		if event.CreatedAt.After(item.ListedAt) {
			item.ListedAt = event.CreatedAt
		}
	}

	return nil
}

func privateTask(t TaskDTO) TaskDTO {
	return TaskDTO{
		ListedAt:   t.ListedAt,
		Redacted:   true,
		Claimed:    t.Claimed,
		ID:         t.ID,
		Online:     t.Online,
		PublishFen: t.PublishFen,
		TaskInput: TaskInput{
			Title:         task.MaskTaskTitle(t.Title),
			CreationFen:   t.CreationFen,
			Tiers:         t.Tiers,
			Platforms:     t.Platforms,
			MediaType:     t.MediaType,
			ClaimLimit:    t.ClaimLimit,
			Difficulty:    t.Difficulty,
			CombinedLikes: t.CombinedLikes,
			PublishDays:   t.PublishDays,
			StartsAt:      t.StartsAt,
			EndsAt:        t.EndsAt,
			RewardAt:      t.RewardAt,
			RewardUntil:   t.RewardUntil,
			RewardMode:    t.RewardMode,
		},
	}
}

func optionsForWork(id string, options []task.PublishingOption, works []WorkDTO, reclaim bool) []task.PublishingOption {
	result := append([]task.PublishingOption(nil), options...)
	for _, work := range works {
		if work.Task.ID != id || reclaim && work.Status == enum.CreativeCancelled {
			continue
		}

		for i, option := range result {
			if !slices.Contains(work.Task.Platforms, option.Platform) {
				continue
			}

			account := work.publishingAccounts[option.Platform]
			handle := work.PublishingHandles[option.Platform]
			if account != "" && account == option.AccountID || handle != "" && strings.EqualFold(handle, option.Handle) || account == "" && handle == "" {
				result[i].Remaining = 0
				if result[i].DisabledReason == "" {
					result[i].DisabledReason = "该账号已经领取过此任务"
				}
			}
		}
	}

	return result
}
