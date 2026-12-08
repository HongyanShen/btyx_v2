package creative

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativetask"
	"baituber.cn/yanxuan/v2/ent/creativetier"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/agreement"
	"baituber.cn/yanxuan/v2/internal/modules/files"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/displaynumber"
	"baituber.cn/yanxuan/v2/internal/platform/money"
	"context"
	"fmt"
	"github.com/shopspring/decimal"
	"net/url"
	"slices"
	"strings"
)

type Service struct {
	*app.Runtime
	Accounts *accounts.Service
}

func (s *Service) Create(ctx context.Context, actor string, in TaskInput) (string, error) {
	fee, err := money.ParseFen(in.CreationFen)
	if err != nil || strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Requirements) == "" || !in.MediaType.Valid() {
		return "", app.Invalid("请填写创作标题、要求、作品类型和创作费")
	}

	if len(in.Tiers) == 0 {
		in.PublishDays = 1
		in.RewardAt = in.EndsAt
		in.RewardUntil = nil
	}

	if len(in.Platforms) == 0 || len(in.Platforms) > 2 || in.PublishDays < 1 || in.PublishDays > 3660 {
		return "", app.Invalid("请选择发布平台和有效的发布天数")
	}

	if in.ClaimLimit < 0 {
		return "", app.Invalid("领取人数上限不能为负数")
	}

	if in.ClaimLimit == 0 {
		in.ClaimLimit = 1
	}

	if err := validateMaterialLink(in.MaterialURL, in.MaterialPassword); err != nil {
		return "", err
	}

	if in.RewardMode == "" {
		in.RewardMode = enum.RewardHighest
		if len(in.Platforms) == 1 {
			in.RewardMode = enum.CreativeRewardMode(in.Platforms[0])
		}
	}

	if in.RewardMode.Label() == "" || in.RewardMode != enum.RewardHighest && !slices.Contains(in.Platforms, enum.Platform(in.RewardMode)) {
		return "", app.Invalid("核算奖励的平台必须在发布平台中")
	}

	for i, p := range in.Platforms {
		if !p.Valid() || slices.Contains(in.Platforms[:i], p) {
			return "", app.Invalid("发布平台无效或重复")
		}
	}

	if in.StartsAt.IsZero() || !in.EndsAt.After(in.StartsAt) || in.RewardAt.Before(in.EndsAt) {
		return "", app.Invalid("请检查投稿和兑奖时间")
	}

	if in.RewardUntil != nil && !in.RewardUntil.After(in.RewardAt) {
		return "", app.Invalid("兑奖截止须晚于兑奖开始")
	}

	if in.Difficulty != "" && in.Difficulty.Label() == "" {
		return "", app.Invalid("请选择有效的创作难度")
	}

	last := 0
	previousUpper := 0
	for _, tier := range in.Tiers {
		amount, err := money.ParseFen(tier.RewardFen)
		if err != nil || !amount.IsPositive() || tier.Likes <= last {
			return "", app.Invalid("点赞门槛须递增，奖励须大于零")
		}

		if (tier.UpperLikes != 0 && tier.UpperLikes <= tier.Likes) || (previousUpper != 0 && previousUpper != tier.Likes) {
			return "", app.Invalid("请检查点赞区间，相邻档位的边界须一致")
		}

		previousUpper = tier.UpperLikes
		last = tier.Likes
	}

	number, err := displaynumber.Task.Next(ctx, s.Client)
	if err != nil {
		return "", err
	}

	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (string, error) {
		for _, id := range in.Files {
			if err := files.ValidateOperatorReference(ctx, tx, actor, id); err != nil {
				return "", err
			}
		}

		projectCode, err := displaynumber.NextProjectCode(ctx, tx, in.Project, "C")
		if err != nil {
			return "", err
		}

		create := tx.CreativeTask.Create().
			SetProject(in.Project).
			SetProjectCode(projectCode).
			SetDisplayNumber(number).
			SetCreatorID(actor).
			SetTitle(in.Title).
			SetRequirements(in.Requirements).
			SetCopyText(in.CopyText).
			SetTopics(in.Topics).
			SetFiles(in.Files).
			SetMediaType(in.MediaType).
			SetPlatforms(in.Platforms).
			SetCreationFen(fee).
			SetPublishFen(decimal.Zero).
			SetPublishDays(in.PublishDays).
			SetCombinedLikes(false).
			SetRewardMode(in.RewardMode).
			SetMaterialURL(in.MaterialURL).
			SetMaterialPassword(in.MaterialPassword).
			SetClaimLimit(in.ClaimLimit).
			SetStartsAt(in.StartsAt).
			SetEndsAt(in.EndsAt).
			SetRewardAt(in.RewardAt).
			SetNillableRewardUntil(in.RewardUntil).
			SetIdeas(in.Ideas).
			SetRestrictions(in.Restrictions).
			SetMaterialNote(in.MaterialNote)
		if in.Difficulty != "" {
			create.SetDifficulty(in.Difficulty)
		}

		record, err := create.Save(ctx)
		if err != nil {
			return "", err
		}

		for _, tier := range in.Tiers {
			amount, _ := money.ParseFen(tier.RewardFen)
			createTier := tx.CreativeTier.Create().
				SetTaskID(record.ID).
				SetLikes(tier.Likes).
				SetRewardFen(amount)
			if tier.UpperLikes != 0 {
				createTier.SetUpperLikes(tier.UpperLikes)
			}

			if err := createTier.Exec(ctx); err != nil {
				return "", err
			}
		}

		return record.ID, app.Audit(ctx, tx, actor, enum.AuditCreativeCreate, record.ID, "",
			fmt.Sprintf("创作费：%s 分；发布平台：%v；发布天数：%d", record.CreationFen.String(), in.Platforms, in.PublishDays))
	})
}

func (s *Service) Visibility(ctx context.Context, actor, id string, online bool) error {
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		row, err := tx.CreativeTask.Query().Where(creativetask.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		if row.Online == online {
			return true, nil
		}

		if err := tx.CreativeTask.UpdateOne(row).SetOnline(online).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditCreativeVisibility, id, "", app.AuditFlag("上架", online))
	})
	return err
}

func (s *Service) Claim(ctx context.Context, uid, id, key string) (string, error) {
	return s.ClaimAccounts(ctx, uid, id, key, nil)
}

func (s *Service) ClaimAccounts(ctx context.Context, uid, id, key string, choices map[enum.Platform]string) (string, error) {
	if err := app.ValidateKey(key); err != nil {
		return "", err
	}

	return app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (string, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return "", app.WrapMissing(err)
		}

		requestKey := uid + ":" + key
		old, err := tx.CreativeWork.Query().
			Where(creativework.Or(creativework.RequestKeyEQ(requestKey), creativework.And(creativework.UserIDEQ(uid), creativework.TaskIDEQ(id), creativework.StatusNEQ(enum.CreativeCancelled)))).
			First(ctx)
		if err == nil {
			if old.TaskID != id {
				return "", app.Conflict("幂等键已用于其他创作任务")
			}

			if err := task.ValidatePublishingReplay(ctx, tx, uid, old.PublishingAccounts, choices); err != nil {
				return "", err
			}

			return old.ID, nil
		}

		if !ent.IsNotFound(err) {
			return "", err
		}

		if err := agreement.CheckEligibility(ctx, tx, uid); err != nil {
			return "", err
		}

		policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return "", err
		}

		row, err := tx.CreativeTask.Query().Where(creativetask.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return "", app.WrapMissing(err)
		}

		now := s.Now()
		day := app.BusinessDay(now)
		if !policy.CreativeOnline || !row.Online || now.Before(row.StartsAt) || !now.Before(row.EndsAt) {
			return "", app.Conflict("创作任务暂不可领取")
		}

		if !policy.ReclaimSame {
			cancelled, err := tx.CreativeWork.Query().Where(creativework.TaskIDEQ(id), creativework.UserIDEQ(uid), creativework.StatusEQ(enum.CreativeCancelled)).Exist(ctx)
			if err != nil {
				return "", err
			}

			if cancelled {
				return "", app.Conflict("该任务取消后不可重新领取")
			}
		}

		if row.ClaimLimit > 0 {
			count, err := tx.CreativeWork.Query().Where(creativework.TaskIDEQ(id), creativework.StatusNEQ(enum.CreativeCancelled)).Count(ctx)
			if err != nil {
				return "", err
			}

			if count >= row.ClaimLimit {
				return "", app.Conflict("该创作任务已领满")
			}
		}

		usage, err := task.LoadDailyUsage(ctx, tx.Client(), uid, day)
		if err != nil {
			return "", err
		}

		if !policy.AllowMixedClaims && usage.Distribution > 0 {
			return "", app.Conflict("今天已领分发任务，不能再领创作任务")
		}

		options, err := task.CreativePublishingOptions(ctx, tx.Client(), uid, day, policy.CreativeLimit)
		if err != nil {
			return "", err
		}

		_, accounts, handles, err := task.ChoosePublishingAccounts(row.Platforms, options, choices)
		if err != nil {
			return "", err
		}

		w, err := tx.CreativeWork.Create().
			SetCreatedAt(now).
			SetUserID(uid).
			SetTaskID(id).
			SetPublishingAccounts(accounts).
			SetPublishingHandles(handles).
			SetCreationFen(row.CreationFen).
			SetBusinessDate(day).
			SetPublishFen(decimal.Zero).
			SetRequestKey(requestKey).
			Save(ctx)
		if err != nil {
			return "", err
		}

		code, err := task.DisplayCode(row.DisplayNumber, row.ProjectCode)
		if err != nil {
			return "", err
		}

		return w.ID, app.Audit(ctx, tx, uid, enum.AuditCreativeClaim, w.ID, "", "任务编号："+code)
	})
}

func taskDTO(ctx context.Context, c *ent.Client, t *ent.CreativeTask) (TaskDTO, error) {
	tiers, err := c.CreativeTier.Query().
		Where(creativetier.TaskIDEQ(t.ID)).
		Order(ent.Asc(creativetier.FieldLikes)).
		All(ctx)
	if err != nil {
		return TaskDTO{}, err
	}

	code, err := task.DisplayCode(t.DisplayNumber, t.ProjectCode)
	if err != nil {
		return TaskDTO{}, err
	}

	claimed, err := c.CreativeWork.Query().Where(creativework.TaskIDEQ(t.ID), creativework.StatusNEQ(enum.CreativeCancelled)).Count(ctx)
	if err != nil {
		return TaskDTO{}, err
	}

	out := TaskDTO{
		Claimed:    claimed,
		TaskCode:   code,
		ID:         t.ID,
		Online:     t.Online,
		PublishFen: "0",
		TaskInput: TaskInput{
			Project:          t.Project,
			Title:            t.Title,
			ClaimLimit:       t.ClaimLimit,
			MaterialURL:      t.MaterialURL,
			MaterialPassword: t.MaterialPassword,
			RewardMode:       t.RewardMode,
			Difficulty:       t.Difficulty,
			Ideas:            t.Ideas,
			Restrictions:     t.Restrictions,
			MaterialNote:     t.MaterialNote,
			RewardUntil:      t.RewardUntil,
			Requirements:     t.Requirements,
			CopyText:         t.CopyText,
			Topics:           t.Topics,
			Files:            t.Files,
			Platforms:        t.Platforms,
			MediaType:        t.MediaType,
			CreationFen:      t.CreationFen.String(),
			PublishDays:      t.PublishDays,
			StartsAt:         t.StartsAt,
			EndsAt:           t.EndsAt,
			RewardAt:         t.RewardAt,
			CombinedLikes:    t.CombinedLikes,
		},
	}
	for _, tier := range tiers {
		out.Tiers = append(out.Tiers, Tier{
			Likes:      tier.Likes,
			UpperLikes: tier.UpperLikes,
			RewardFen:  tier.RewardFen.String(),
		})
	}

	return out, nil
}

func validateMaterialLink(address, password string) error {
	if address != "" {
		link, err := url.ParseRequestURI(address)
		if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil {
			return app.Invalid("请填写有效的 HTTPS 网盘链接")
		}
	} else if password != "" {
		return app.Invalid("请先填写网盘链接")
	}

	return nil
}
