package main

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"net/http/httptest"
	"testing"
)

func TestAccountHomeSurvivesLoginAndPreservesSharedProfile(t *testing.T) {
	const next = "/platform-accounts/xhs/home?handle=1234567890"
	if nextPage(next) != next {
		t.Error("账号链接登录后必须继续打开原平台账号")
	}

	const shared = "https://www.xiaohongshu.com/user/profile/abcdef1234567890abcdef12?xsec_token=fixture&xsec_source=app_share"
	link := playerAccount("个人主页 "+shared, enum.PlatformXiaohongshu)
	if link.URL != shared {
		t.Fatal("分享主页的访问参数丢失")
	}
}

func TestAccountHomeUsesVerifiedProfilesAndPlatformFallback(t *testing.T) {
	service := testkit.Service(t, "../../..")
	bootstrapTestAdmin(t, service)
	ctx := t.Context()
	operator, err := service.LoginAdmin(ctx, testAdminUsername, testAdminPassword)
	if err != nil {
		t.Fatal(err)
	}

	router := testAdminRouter(t, service)
	service.Accounts.Reader = okdata.Client{}
	check := func(path, want string) {
		t.Helper()
		request := httptest.NewRequest("GET", path, nil)
		setAdminSession(request, operator.Token)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != 302 || response.Header().Get("Location") != want {
			t.Fatalf("主页跳转 %d %s", response.Code, response.Header().Get("Location"))
		}
	}
	const path = "/platform-accounts/xhs/home?handle=1234567890"
	check(path, "https://www.xiaohongshu.com/search_result?keyword=1234567890")
	check("/platform-accounts/dy/home?handle=example", "https://www.douyin.com/search/example?type=user")
	member, err := service.DemoLogin(ctx, "profile-links")
	if err != nil {
		t.Fatal(err)
	}

	if err := service.Client.DistributionAccount.Create().
		SetUserID(member.UserID).
		SetPlatform(enum.PlatformXiaohongshu).
		SetHandle("1234567890").
		SetAccountID("abcdef1234567890abcdef12").
		Exec(ctx); err != nil {
		t.Fatal(err)
	}

	check(path, "https://www.xiaohongshu.com/user/profile/abcdef1234567890abcdef12")
}
