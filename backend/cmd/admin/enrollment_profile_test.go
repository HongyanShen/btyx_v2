package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/ent/userenrollment"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/testkit"
)

func TestApplicantProfileOpensSelectedEnrollment(t *testing.T) {
	service := testkit.Service(t, "../../..")
	bootstrapTestAdmin(t, service)
	ctx := t.Context()
	operator, err := service.LoginAdmin(ctx, testAdminUsername, testAdminPassword)
	if err != nil {
		t.Fatal(err)
	}

	member, err := service.DemoLogin(ctx, "current-profile")
	if err != nil {
		t.Fatal(err)
	}

	record, err := service.Client.UserEnrollment.Create().
		SetUserID(member.UserID).
		SetIsCurrent(false).
		SetStatus(enum.EnrollmentRejected).
		SetApplicantNickname("历史报名人").
		SetPlatformAccounts(map[enum.Platform][]string{enum.PlatformDouyin: {"first", "second"}}).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	currentPhone, err := service.Encrypt("13800001234")
	if err != nil {
		t.Fatal(err)
	}

	err = service.Client.UserVerification.Create().
		SetUserID(member.UserID).
		SetContactPhoneCipher(currentPhone).
		Exec(ctx)
	if err != nil {
		t.Fatal(err)
	}

	router := testAdminRouter(t, service)
	path := enrollmentLink(1, "rejected", "", member.UserID, record.ID, "details")
	request := httptest.NewRequest("GET", path, nil)
	setAdminSession(request, operator.Token)
	request.Header.Set("HX-Request", "true")
	request.Header.Set("HX-Target", "enrollment-dialog-slot")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("打开报名人详情返回 %d", response.Code)
	}

	for _, want := range []string{"历史报名人", "实名信息", "分发账号", "first", "second", "报名时间", "分发任务", "创作任务"} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("报名人详情缺少 %s", want)
		}
	}

	reader, err := service.CreateOperator(ctx, operator.UserID, identity.CreateOperatorInput{
		Username: "enrollment-profile-reader",
		Password: "reader-check-only-2026",
		OperatorGrants: identity.OperatorGrants{
			Pages:     []string{"/users"},
			Endpoints: []string{"GET /users"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	session, err := service.LoginAdmin(ctx, reader.Username, "reader-check-only-2026")
	if err != nil {
		t.Fatal(err)
	}

	restricted := httptest.NewRequest("GET", path, nil)
	setAdminSession(restricted, session.Token)
	restricted.Header.Set("HX-Request", "true")
	restricted.Header.Set("HX-Target", "enrollment-dialog-slot")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, restricted)
	body := response.Body.String()
	if response.Code != 200 || !strings.Contains(body, "历史报名人") {
		t.Fatal("只读运营应能查看报名快照")
	}

	for _, private := range []string{"身份证号", "身份证照片", "分发任务", "创作任务", "138****1234"} {
		if strings.Contains(body, private) {
			t.Errorf("只读历史报名详情意外包含 %s", private)
		}
	}
}

func TestReapplicationReviewShowsPreviousDecision(t *testing.T) {
	service := testkit.Service(t, "../../..")
	bootstrapTestAdmin(t, service)
	ctx := t.Context()
	operator, err := service.LoginAdmin(ctx, testAdminUsername, testAdminPassword)
	if err != nil {
		t.Fatal(err)
	}

	member, err := service.Client.User.Create().Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	err = service.Client.UserEnrollment.Create().
		SetUserID(member.ID).
		SetIsCurrent(false).
		SetStatus(enum.EnrollmentRejected).
		SetReason("小红书号近 30 天没有更新").
		SetRecentPost(false).
		SetNewAccount(false).
		SetAgeGroup(enum.EnrollmentAge25To30).
		Exec(ctx)
	if err != nil {
		t.Fatal(err)
	}

	pending, err := service.Client.UserEnrollment.Create().
		SetUserID(member.ID).
		SetApplicantNickname("周周爱分享").
		SetStatus(enum.EnrollmentPending).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	path := enrollmentLink(1, "pending", "", member.ID, pending.ID, "review")
	request := httptest.NewRequest("GET", path, nil)
	setAdminSession(request, operator.Token)
	request.Header.Set("HX-Request", "true")
	request.Header.Set("HX-Target", "enrollment-dialog-slot")
	response := httptest.NewRecorder()
	router := testAdminRouter(t, service)
	router.ServeHTTP(response, request)
	body := response.Body.String()
	for _, want := range []string{"重新复核 周周爱分享", "上次拒绝的原因", "小红书号近 30 天没有更新", `name="age_group" value="25_30" checked`} {
		if response.Code != 200 || !strings.Contains(body, want) {
			t.Errorf("重报复核缺少 %s", want)
		}
	}

	if os.Getenv("BTYX_ADMIN_BROWSER") != "1" {
		return
	}

	err = service.Client.UserVerification.Create().
		SetUserID(member.ID).
		SetVerifiedAt(service.Now()).
		Exec(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"rapper", "时尚", "女性", "大学生", "宝妈", "白领"} {
		if _, err := service.CreateMarketingTag(ctx, operator.UserID, name); err != nil {
			t.Fatal(err)
		}
	}

	browserEnrollmentFixture(t, ctx, service)
	multi, err := service.Client.UserEnrollment.Query().
		Where(userenrollment.ApplicantNicknameEQ("报名回归用户")).
		Only(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		err := service.Client.DistributionAccount.Create().
			SetUserID(multi.UserID).
			SetEnrollmentID(multi.ID).
			SetPlatform(platform).
			SetAccountID(string(platform) + "-fixture").
			SetHandle(string(platform) + "-fixture").
			SetReviewStatus(enum.EnrollmentPending).
			Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(router)
	defer server.Close()

	command := exec.CommandContext(ctx, "node", "browser/verify-reapplication.mjs")
	command.Dir = "tests"
	command.Env = append(os.Environ(), "BTYX_BROWSER_URL="+server.URL, "BTYX_BROWSER_USER="+testAdminUsername, "BTYX_BROWSER_PASSWORD="+testAdminPassword)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("复核弹窗浏览器验收失败 %v\n%s", err, output)
	}
}
