package accounts

import (
	"context"
	"errors"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

type Service struct {
	*app.Runtime
	Reader okdata.Reader
}

type BindInput struct {
	Platform enum.Platform `json:"platform"`
	Value    string        `json:"value"`
}

type Account struct {
	ID       string        `json:"id"`
	Platform enum.Platform `json:"platform"`
	Handle   string        `json:"handle"`
	Nickname string        `json:"nickname"`
}

type List struct {
	Limit    int       `json:"limit"`
	Accounts []Account `json:"accounts"`
}

func (s *Service) List(ctx context.Context, uid string) (List, error) {
	policy, err := task.LoadMarketingPolicy(ctx, s.Client)
	if err != nil {
		return List{}, err
	}

	rows, err := s.Client.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid)).
		Order(ent.Asc(distributionaccount.FieldCreatedAt)).All(ctx)
	if err != nil {
		return List{}, err
	}

	out := List{
		Limit:    policy.AccountLimit,
		Accounts: make([]Account, 0, len(rows)),
	}
	for _, row := range rows {
		out.Accounts = append(out.Accounts, Account{
			ID:       row.ID,
			Platform: row.Platform,
			Handle:   row.Handle,
			Nickname: row.Nickname,
		})
	}

	return out, nil
}

func (s *Service) Bind(ctx context.Context, actor, uid string, input BindInput) error {
	info, err := s.Reader.Account(ctx, input.Platform, input.Value)
	if err != nil {
		return err
	}

	_, err = app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		previous, err := tx.DistributionAccount.Query().Where(distributionaccount.PlatformEQ(input.Platform), distributionaccount.AccountIDEQ(info.ID)).Only(ctx)
		if err == nil {
			if previous.UserID == uid {
				return false, nil
			}

			return false, app.Conflict("该账号已绑定其他分发员")
		}

		if !ent.IsNotFound(err) {
			return false, err
		}

		policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
		if err != nil {
			return false, err
		}

		count, err := tx.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid), distributionaccount.PlatformEQ(input.Platform)).Count(ctx)
		if err != nil {
			return false, err
		}

		if count >= policy.AccountLimit {
			return false, app.Conflict("该平台分发账号已达上限")
		}

		row, err := tx.DistributionAccount.Create().SetUserID(uid).SetPlatform(input.Platform).SetAccountID(info.ID).
			SetNickname(info.Name).SetHandle(info.Username).Save(ctx)
		if ent.IsConstraintError(err) {
			return false, app.Conflict("该账号已绑定其他分发员")
		}

		if err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditAccountBind, row.ID, "", "分发员编号："+uid)
	})
	return err
}

func (s *Service) Remove(ctx context.Context, actor, uid, id string) error {
	_, err := app.Transaction(ctx, s.Runtime, func(tx *ent.Tx) (bool, error) {
		if _, err := tx.User.Query().Where(user.IDEQ(uid)).ForUpdate().Only(ctx); err != nil {
			return false, app.WrapMissing(err)
		}

		row, err := tx.DistributionAccount.Query().Where(distributionaccount.IDEQ(id), distributionaccount.UserIDEQ(uid)).ForUpdate().Only(ctx)
		if ent.IsNotFound(err) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		if err := tx.DistributionAccount.DeleteOne(row).Exec(ctx); err != nil {
			return false, err
		}

		return true, app.Audit(ctx, tx, actor, enum.AuditAccountUnbind, id, "", "分发员编号："+uid)
	})
	return err
}

func RequireAuthor(ctx context.Context, tx *ent.Tx, uid string, platform enum.Platform, post okdata.Post) error {
	if post.Author.ID == "" {
		return errors.New("missing verified platform author")
	}

	_, err := tx.DistributionAccount.Query().Where(distributionaccount.UserIDEQ(uid), distributionaccount.PlatformEQ(platform), distributionaccount.AccountIDEQ(post.Author.ID)).ForShare().Only(ctx)
	if ent.IsNotFound(err) {
		return app.Invalid("作品作者不属于你已绑定的分发账号，请检查链接或先绑定账号")
	}

	return err
}
