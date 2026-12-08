package creative

import (
	"context"
	"fmt"
	"slices"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativelink"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
	"github.com/shopspring/decimal"
)

func reward(tiers []Tier, likes int) decimal.Decimal {
	amount := decimal.Zero
	for _, tier := range tiers {
		if likes < tier.Likes {
			break
		}

		amount = decimal.RequireFromString(tier.RewardFen)
	}

	return amount
}

func creativeAward(tiers []Tier, likes map[enum.Platform]int, mode enum.CreativeRewardMode, combined bool) decimal.Decimal {
	if mode == enum.RewardDouyin || mode == enum.RewardXiaohongshu {
		return reward(tiers, likes[enum.Platform(mode)])
	}

	total := decimal.Zero
	sum := 0
	for _, count := range likes {
		sum += count
		amount := reward(tiers, count)
		if mode == enum.RewardHighest {
			total = decimal.Max(total, amount)
		} else {
			total = total.Add(amount)
		}
	}

	if mode == "" && combined {
		return reward(tiers, sum)
	}

	return total
}

func (s *Service) SaveLikes(ctx context.Context, actor, id string, in PlatformLikes) error {
	if !in.Platform.Valid() || in.Likes == nil || *in.Likes < 0 || *in.Likes > 2147483647 {
		return app.Invalid("请选择发布平台并填写有效的点赞数")
	}

	return s.change(ctx, id, "", func(tx *ent.Tx, w *ent.CreativeWork, _ *ent.CreativeTask) error {
		if w.Status != enum.CreativeLinked {
			return app.Conflict("仅待核点赞的作品可以修改点赞数")
		}

		link, err := tx.CreativeLink.Query().
			Where(creativelink.WorkIDEQ(id), creativelink.PlatformEQ(in.Platform)).
			Only(ctx)
		if err != nil {
			return app.WrapMissing(err)
		}

		if link.Likes != nil && *link.Likes == *in.Likes {
			return nil
		}

		if err := tx.CreativeLink.UpdateOne(link).SetLikes(*in.Likes).Exec(ctx); err != nil {
			return err
		}

		return app.Audit(ctx, tx, actor, enum.AuditCreativeReview, id, "保存平台点赞数",
			fmt.Sprintf("平台：%s；点赞数：%d", in.Platform, *in.Likes))
	})
}

func (s *Service) Award(ctx context.Context, actor, id string, in AwardInput) error {
	return s.change(ctx, id, "", func(tx *ent.Tx, w *ent.CreativeWork, t *ent.CreativeTask) error {
		if w.Status != enum.CreativeLinked && w.Status != enum.CreativeRewarded {
			return app.Conflict("作品尚未提交链接")
		}

		links, err := tx.CreativeLink.Query().Where(creativelink.WorkIDEQ(id)).All(ctx)
		if err != nil {
			return err
		}

		if len(links) != len(t.Platforms) || len(in.Links) != len(links) {
			return app.Invalid("请逐平台核对发布链接并填写点赞数")
		}

		settings, err := taskDTO(ctx, tx.Client(), t)
		if err != nil {
			return err
		}

		if len(settings.Tiers) == 0 {
			return app.Conflict("这项任务未设置点赞奖励")
		}

		likes := make(map[enum.Platform]int, len(links))
		for _, link := range links {
			index := slices.IndexFunc(in.Links, func(input PlatformLikes) bool { return input.Platform == link.Platform })
			if index < 0 {
				return app.Invalid("缺少平台点赞数")
			}

			input := in.Links[index]
			if input.Likes == nil || *input.Likes < 0 || *input.Likes > 2147483647 {
				return app.Invalid("请填写有效的点赞数")
			}

			if w.Status == enum.CreativeRewarded {
				if link.Likes == nil || *input.Likes != *link.Likes {
					return app.Conflict("奖励已经核定")
				}

				continue
			}

			if s.Now().Before(t.RewardAt) || s.Now().Before(app.BeijingTime(link.CreatedAt).AddDate(0, 0, t.PublishDays)) {
				return app.Conflict("未到兑奖时间")
			}

			likes[link.Platform] = *input.Likes

			if err := tx.CreativeLink.UpdateOne(link).SetLikes(*input.Likes).Exec(ctx); err != nil {
				return err
			}
		}

		if w.Status == enum.CreativeRewarded {
			return nil
		}

		total := creativeAward(settings.Tiers, likes, t.RewardMode, t.CombinedLikes)

		if err := addEarning(ctx, tx, w, total, true, s.Now()); err != nil {
			return err
		}

		if err := tx.CreativeWork.UpdateOne(w).SetStatus(enum.CreativeRewarded).Exec(ctx); err != nil {
			return err
		}

		if err := s.Notify(ctx, tx, w.UserID, "点赞奖励已核定", t.Title, id, wxnotice.TaskStatus(t.Title, "点赞奖励已核定", "请查看奖励明细", "subpackages/task/creative/index?work="+id)); err != nil {
			return err
		}

		return app.Audit(ctx, tx, actor, enum.AuditCreativeReward, id, "点赞奖励 "+total.String()+" 分", "奖励金额："+total.String()+" 分")
	})
}
