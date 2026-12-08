package business

import (
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
	"context"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/userenrollment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"

	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/database"
)

func OpenTest(ctx context.Context, path string) (*Service, func(), error) {
	c, e := config.Load(path)
	if e != nil {
		return nil, nil, e
	}

	c.Schema = "btyx_test_" + NewID()
	// PostgreSQL folds unquoted identifiers; schema names use lower case throughout.
	c.Schema = strings.ToLower(c.Schema)
	c.Demo = true
	c.OKDataAPIKey = ""
	c.VerifyPlatformAccounts = true
	c.VerifySubmissionLinks = true
	if e = database.Migrate(ctx, c); e != nil {
		return nil, nil, e
	}

	s, e := New(ctx, c)
	if e != nil {
		database.DropTest(ctx, c)
		return nil, nil, e
	}

	s.SettlementService.LookupPost = func(context.Context, enum.Platform, string) (okdata.Post, error) { return okdata.Post{ID: "work"}, nil }
	s.Accounts.Reader = &okdatafixture.Reader{}
	s.Now = func() time.Time {
		return time.Date(2026, 11, 16, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	}
	_, e = s.Client.Agreement.Create().
		SetTitle("测试协议").
		SetBody("测试营销任务协议").
		SetCreatorID("admin").
		Save(ctx)
	return s, func() {
		s.Close()
		database.DropTest(context.Background(), c)
	}, e
}

func (s *Service) PrepareTestUser(ctx context.Context, uid string) error {
	if err := s.prepareEnrollment(ctx, uid); err != nil {
		return err
	}

	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		if err := s.Accounts.Bind(ctx, "fixture-operator", uid, accounts.BindInput{
			Platform: platform,
			Value:    uid,
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) prepareEnrollment(ctx context.Context, uid string) error {
	current, err := s.Client.UserEnrollment.Query().
		Where(userenrollment.UserIDEQ(uid), userenrollment.IsCurrentEQ(true)).
		Only(ctx)
	if ent.IsNotFound(err) {
		err = s.Client.UserEnrollment.Create().SetUserID(uid).SetStatus(enum.EnrollmentApproved).Exec(ctx)
	} else if err == nil {
		err = s.Client.UserEnrollment.UpdateOne(current).SetStatus(enum.EnrollmentApproved).Exec(ctx)
	}

	if err != nil {
		return err
	}

	return s.Consent(ctx, uid)
}
