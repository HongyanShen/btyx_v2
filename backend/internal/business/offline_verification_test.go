package business

import (
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/enrollment"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
)

func TestOfflineSubmissionAndRestoringAuthorVerification(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	s.Config.VerifyPlatformAccounts = false
	s.Config.VerifySubmissionLinks = false
	s.Accounts.Reader = okdata.Client{}
	member, err := s.DemoLogin(ctx, "offline-verification")
	if err != nil {
		t.Fatal(err)
	}

	input := enrollment.CheckAccountsInput{PlatformAccounts: map[enum.Platform][]string{
		enum.PlatformDouyin:      {member.UserID},
		enum.PlatformXiaohongshu: {"valid_01", "bad value"},
	}}
	check, err := s.CheckEnrollmentAccounts(ctx, member.UserID, input)
	if err != nil || len(check.Issues) != 1 || check.Issues[0].Index != 1 {
		t.Fatalf("offline format check = %+v, %v", check, err)
	}

	if err := s.Client.UserVerification.Create().SetUserID(member.UserID).SetVerifiedAt(s.Now()).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	terms, err := s.CurrentAgreement(ctx)
	if err != nil {
		t.Fatal(err)
	}

	input.PlatformAccounts[enum.PlatformXiaohongshu] = []string{"valid_01"}
	err = s.Apply(ctx, member.UserID, ApplyInput{
		PlatformAccounts: input.PlatformAccounts,
		Douyin:           member.UserID,
		XHS:              "valid_01",
		AgreementID:      terms.ID,
		Phone:            "13800000000",
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.ReviewEnrollment(ctx, "operator", member.UserID, true, "", nil, nil); err != nil {
		t.Fatal(err)
	}

	bind := accounts.BindInput{
		Platform: enum.PlatformDouyin,
		Value:    member.UserID,
	}
	if err := s.Accounts.Bind(ctx, "operator", member.UserID, bind); err != nil {
		t.Fatal(err)
	}

	check, err = s.CheckEnrollmentAccounts(ctx, "other", input)
	if err != nil || len(check.Issues) != 2 {
		t.Fatalf("offline duplicate check = %+v, %v", check, err)
	}

	task, err := s.CreateTask(ctx, "operator", TaskInput{
		Title:     "发布测试",
		Body:      "发布作品",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	})
	if err != nil {
		t.Fatal(err)
	}

	job, err := s.Claim(ctx, member.UserID, task.TaskID, "offline-claim")
	if err != nil {
		t.Fatal(err)
	}

	link := SubmitInput{
		Platform: enum.PlatformDouyin,
		URL:      "https://v.douyin.com/offline/",
	}
	if err := s.Submit(ctx, member.UserID, job.ID, link); err != nil {
		t.Fatal(err)
	}

	row, err := s.Client.Submission.Query().Only(ctx)
	if err != nil || row.AuthorAccountID != "" || row.ObservedLikes != nil || row.PublishedAt != nil {
		t.Fatalf("unexpected offline submission: %+v, %v", row, err)
	}

	s.Config.VerifySubmissionLinks = true
	s.Config.VerifyPlatformAccounts = true
	s.Accounts.Reader = &okdatafixture.Reader{}
	link.URL = "https://v.douyin.com/restored/"
	if err := okdatafixture.Submit(ctx, s.SubmissionService, member.UserID, job.ID, link); err != nil {
		t.Fatalf("online author check of offline account: %v", err)
	}

	if count, err := s.Client.DistributionAccount.Query().Count(ctx); err != nil || count != 2 {
		t.Fatalf("restored checks duplicated account: %d, %v", count, err)
	}

	s.Config.VerifySubmissionLinks = false
	s.Accounts.Reader = okdata.Client{}
	link.URL = "https://v.douyin.com/replacement/"
	if err := s.Submit(ctx, member.UserID, job.ID, link); err != nil {
		t.Fatal(err)
	}

	row, err = s.Client.Submission.Query().Only(ctx)
	if err != nil || row.AuthorAccountID != "" || row.Revision != 3 {
		t.Fatalf("offline replacement kept verified metadata: %+v, %v", row, err)
	}
}

func TestCreativeLinksWithoutPlatformLookup(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	s.Config.VerifySubmissionLinks = false
	s.Accounts.Reader = okdata.Client{}
	member, err := s.DemoLogin(ctx, "offline-creative")
	if err != nil {
		t.Fatal(err)
	}

	s.Config.VerifyPlatformAccounts = false
	if err := s.PrepareTestUser(ctx, member.UserID); err != nil {
		t.Fatal(err)
	}

	taskID, err := s.Creative.Create(ctx, "operator", creative.TaskInput{
		Title:        "创作",
		Project:      "测试",
		Requirements: "发布作品",
		ClaimLimit:   1,
		MediaType:    enum.FilePNG,
		CreationFen:  "100",
		PublishDays:  1,
		StartsAt:     s.Now(),
		EndsAt:       s.Now().AddDate(0, 0, 1),
		RewardAt:     s.Now().AddDate(0, 0, 2),
		Platforms:    []enum.Platform{enum.PlatformDouyin},
		Tiers: []creative.Tier{{
			Likes:     100,
			RewardFen: "50",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	workID, err := s.Creative.Claim(ctx, member.UserID, taskID, "offline-creative-claim")
	if err != nil {
		t.Fatal(err)
	}

	err = s.Client.CreativeWork.UpdateOneID(workID).SetStatus(enum.CreativeApproved).Exec(ctx)
	if err != nil {
		t.Fatal(err)
	}

	input := creative.LinksInput{Links: []creative.PublishedLink{{
		Platform: enum.PlatformDouyin,
		URL:      "https://v.douyin.com/creative/",
	}}}
	if err := s.Creative.Links(ctx, member.UserID, workID, input); err != nil {
		t.Fatal(err)
	}

	if err := s.Creative.Links(ctx, member.UserID, workID, input); err != nil {
		t.Fatal(err)
	}

	if err := s.Creative.Review(ctx, "operator", workID, creative.ReviewInput{
		Platform: enum.PlatformDouyin,
		Revision: 1,
		Approve:  true,
	}); err != nil {
		t.Fatal(err)
	}

	if count, err := s.Client.CreativeEarning.Query().Count(ctx); err != nil || count != 1 {
		t.Fatalf("creative link retry produced %d earnings: %v", count, err)
	}
}
