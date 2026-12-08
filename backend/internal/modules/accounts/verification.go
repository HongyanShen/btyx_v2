package accounts

import (
	"context"
	"strings"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/distributionaccount"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

func (s *Service) ResolveAccount(ctx context.Context, platform enum.Platform, value string) (okdata.Account, error) {
	input, err := okdata.InputAccount(platform, value)
	if err != nil {
		return okdata.Account{}, err
	}

	info := input
	match := distributionaccount.AccountIDIn(input.ID, input.Username)
	if s.Config.VerifyPlatformAccounts {
		info, err = s.Reader.Account(ctx, platform, value)
		if err != nil {
			return okdata.Account{}, err
		}

		match = distributionaccount.AccountIDIn(input.ID, info.ID, okdata.InputAccountPrefix+strings.ToLower(info.Username))
	} else if strings.HasPrefix(input.ID, okdata.InputAccountPrefix) && !strings.Contains(input.Username, "://") {
		match = distributionaccount.Or(match, distributionaccount.HandleEqualFold(input.Username))
	}

	// Keep the original binding key across config changes. Existing claims refer to it.
	row, err := s.Client.DistributionAccount.Query().Where(distributionaccount.PlatformEQ(platform), match).Only(ctx)
	if ent.IsNotFound(err) {
		return info, nil
	}

	if ent.IsNotSingular(err) {
		return okdata.Account{}, app.Conflict("该平台账号对应多个绑定，请联系运营复核")
	}

	if err != nil {
		return okdata.Account{}, err
	}

	info.ID = row.AccountID
	return info, nil
}

type SubmissionPost struct {
	okdata.Post
	bindingID string
}

func (s *Service) SubmissionPost(ctx context.Context, uid string, platform enum.Platform, link, selected string) (SubmissionPost, error) {
	if !s.Config.VerifySubmissionLinks {
		return SubmissionPost{}, nil
	}

	post, err := s.Reader.Post(ctx, platform, link)
	if err != nil {
		return SubmissionPost{}, err
	}

	result := SubmissionPost{
		Post:      post,
		bindingID: post.Author.ID,
	}
	if selected != "" && !strings.HasPrefix(selected, okdata.InputAccountPrefix) {
		return result, nil
	}

	query := s.Client.DistributionAccount.Query().Where(
		distributionaccount.UserIDEQ(uid),
		distributionaccount.PlatformEQ(platform),
		distributionaccount.ReviewStatusEQ(enum.EnrollmentApproved),
	)
	if selected != "" {
		query.Where(distributionaccount.AccountIDEQ(selected))
	}

	rows, err := query.All(ctx)
	if err != nil {
		return SubmissionPost{}, err
	}

	for _, row := range rows {
		if row.AccountID == post.Author.ID {
			return result, nil
		}

		if strings.HasPrefix(row.AccountID, okdata.InputAccountPrefix) && post.Author.Username != "" && strings.EqualFold(post.Author.Username, row.Handle) {
			result.bindingID = row.AccountID
			return result, nil
		}
	}

	// Accounts entered during an outage can still be checked after verification resumes.
	var lookupErr error
	for _, row := range rows {
		if !strings.HasPrefix(row.AccountID, okdata.InputAccountPrefix) {
			continue
		}

		account, err := s.Reader.Account(ctx, platform, row.Handle)
		if err != nil {
			lookupErr = err
			continue
		}

		if account.ID == post.Author.ID {
			result.bindingID = row.AccountID
			return result, nil
		}
	}

	return result, lookupErr
}

func (s *Service) RequireAuthor(ctx context.Context, tx *ent.Tx, uid string, platform enum.Platform, selected string, post SubmissionPost) error {
	if !s.Config.VerifySubmissionLinks {
		return nil
	}

	if post.Author.ID == "" {
		return app.Conflict("平台提交已更新，请刷新后重试")
	}

	if selected != "" && selected != post.bindingID {
		return app.Invalid("作品作者与领取时选择的发布账号不符")
	}

	_, err := tx.DistributionAccount.Query().Where(
		distributionaccount.UserIDEQ(uid),
		distributionaccount.PlatformEQ(platform),
		distributionaccount.AccountIDEQ(post.bindingID),
		distributionaccount.ReviewStatusEQ(enum.EnrollmentApproved),
	).ForShare().Only(ctx)
	if ent.IsNotFound(err) {
		return app.Invalid("作品作者不属于你已绑定的分发账号，请检查链接或先绑定账号")
	}

	return err
}
