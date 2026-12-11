package creative

import (
	"context"
	"slices"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativeearning"
	"baituber.cn/yanxuan/v2/ent/creativetask"
	"baituber.cn/yanxuan/v2/ent/creativetier"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/files"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/money"
	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
)

type EditInput struct {
	ClaimLimit       *int     `json:"claim_limit,omitempty"`
	MaterialURL      *string  `json:"material_url,omitempty"`
	MaterialPassword *string  `json:"material_password,omitempty"`
	ClearTiers       bool     `json:"clear_tiers,omitempty"`
	Title            string   `json:"title"`
	Requirements     string   `json:"requirements"`
	Copy             string   `json:"copy"`
	Topics           string   `json:"topics"`
	CreationFen      string   `json:"creation_fen"`
	Files            []string `json:"files"`
}

func (s *Service) Edit(ctx context.Context, actor, id string, input EditInput) error {
	fee, err := money.ParseFen(input.CreationFen)
	if err != nil || fee.IsNegative() || strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Requirements) == "" {
		return app.Invalid("请填写标题、要求和有效的创作费")
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		record, err := tx.CreativeTask.Query().Where(creativetask.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return false, app.WrapMissing(err)
		}

		limit := record.ClaimLimit
		if input.ClaimLimit != nil {
			limit = *input.ClaimLimit
			claimed, err := tx.CreativeWork.Query().Where(creativework.TaskIDEQ(id), creativework.StatusNEQ(enum.CreativeCancelled)).Count(ctx)
			if err != nil {
				return false, err
			}

			if limit < 1 || limit < claimed {
				return false, app.Invalid("领取名额须至少为 1，且不能低于已领取份数")
			}
		}

		link, password := record.MaterialURL, record.MaterialPassword
		if input.MaterialURL != nil {
			link = *input.MaterialURL
		}

		if input.MaterialPassword != nil {
			password = *input.MaterialPassword
		}

		if err := validateMaterialLink(link, password); err != nil {
			return false, err
		}

		cleared := 0
		if input.ClearTiers {
			cleared, err = tx.CreativeTier.Delete().Where(creativetier.TaskIDEQ(id)).Exec(ctx)
			if err != nil {
				return false, err
			}
		}

		if cleared == 0 && limit == record.ClaimLimit && link == record.MaterialURL && password == record.MaterialPassword && record.Title == input.Title && record.Requirements == input.Requirements && record.CopyText == input.Copy && record.Topics == input.Topics && record.CreationFen.Equal(fee) && (input.Files == nil || slices.Equal(input.Files, record.Files)) {
			return false, nil
		}

		for _, file := range input.Files {
			if err := files.ValidateOperatorReference(ctx, tx, actor, file); err != nil {
				return false, err
			}
		}

		update := tx.CreativeTask.UpdateOne(record).SetClaimLimit(limit).SetMaterialURL(link).SetMaterialPassword(password).SetTitle(input.Title).SetRequirements(input.Requirements).SetCopyText(input.Copy).SetTopics(input.Topics).SetCreationFen(fee)
		if input.Files != nil {
			update.SetFiles(input.Files)
		}

		if err := update.Exec(ctx); err != nil {
			return false, err
		}

		policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
		}

		works, err := tx.CreativeWork.Query().Where(creativework.TaskIDEQ(id), creativework.StatusNEQ(enum.CreativeCancelled)).Order(ent.Asc(creativework.FieldID)).ForUpdate().All(ctx)
		if err != nil {
			return false, err
		}

		for _, work := range works {
			credited, err := tx.CreativeEarning.Query().Where(creativeearning.WorkIDEQ(work.ID), creativeearning.BatchIDNEQ("")).Exist(ctx)
			if err != nil {
				return false, err
			}

			if credited {
				continue
			}

			if policy.RepricePending && !record.CreationFen.Equal(fee) {
				if err := tx.CreativeWork.UpdateOne(work).SetCreationFen(fee).Exec(ctx); err != nil {
					return false, err
				}

				if _, err := tx.CreativeEarning.Update().Where(creativeearning.WorkIDEQ(work.ID), creativeearning.BatchIDEQ(""), creativeearning.LikesRewardEQ(false)).SetAmountFen(fee).Save(ctx); err != nil {
					return false, err
				}
			}

			card := wxnotice.TaskStatus(input.Title, "任务内容已更新", "请查看最新创作要求", "subpackages/task/creative/index?work="+work.ID)
			if err := s.Notify(ctx, tx, work.UserID, "任务内容已更新", input.Title, work.ID, card); err != nil {
				return false, err
			}
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditTaskPublishVersion, id, "修改创作任务", input.Title)
	})
	return err
}
