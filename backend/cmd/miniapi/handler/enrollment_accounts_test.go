package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	minihandler "baituber.cn/yanxuan/v2/cmd/miniapi/handler"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/enrollment"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
)

type enrollmentAccountReader struct {
	okdatafixture.Reader
}

type simultaneousAccountReader struct {
	okdatafixture.Reader
	douyinStarted chan struct{}
	xhsStarted    chan struct{}
}

func (reader *simultaneousAccountReader) Account(ctx context.Context, platform enum.Platform, value string) (okdata.Account, error) {
	other := reader.douyinStarted
	if platform == enum.PlatformDouyin {
		close(reader.douyinStarted)
		other = reader.xhsStarted
	} else {
		close(reader.xhsStarted)
	}

	select {
	case <-other:
		return reader.Reader.Account(ctx, platform, value)
	case <-ctx.Done():
		return okdata.Account{}, ctx.Err()
	}
}

func TestEnrollmentLooksUpBothPlatformsConcurrently(t *testing.T) {
	services := testkit.Service(t, "../../../..")
	services.Accounts.Reader = &simultaneousAccountReader{
		douyinStarted: make(chan struct{}),
		xhsStarted:    make(chan struct{}),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	input := enrollment.CheckAccountsInput{
		PlatformAccounts: map[enum.Platform][]string{
			enum.PlatformDouyin:      {"douyin-test"},
			enum.PlatformXiaohongshu: {"xhs-test"},
		},
	}
	check, err := services.CheckEnrollmentAccounts(ctx, "fixture", input)
	if err != nil || len(check.Issues) != 0 {
		t.Fatalf("the two platform lookups must overlap: %+v, %v", check, err)
	}
}

func (reader *enrollmentAccountReader) Account(ctx context.Context, platform enum.Platform, value string) (okdata.Account, error) {
	if value == "missing" {
		return okdata.Account{}, app.Invalid("未找到该账号，请核对账号后再试")
	}

	if value == "unavailable" {
		return okdata.Account{}, &app.Error{
			Status:  http.StatusServiceUnavailable,
			Code:    enum.ErrorUnavailable,
			Message: "平台数据暂时无法核实，请稍后重试",
		}
	}

	return reader.Reader.Account(ctx, platform, value)
}

func TestCheckEnrollmentAccountsReportsEachFieldBeforeConsent(t *testing.T) {
	ctx := context.Background()
	services := testkit.Service(t, "../../../..")
	services.Accounts.Reader = &enrollmentAccountReader{}
	router := minihandler.NewRouter(services)
	login, err := services.DemoLogin(ctx, "check-enrollment-accounts")
	if err != nil {
		t.Fatal(err)
	}

	check := func(body string, expectedStatus int) []enrollment.AccountIssue {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/enrollment/check-accounts", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+login.Token)
		result := httptest.NewRecorder()
		router.ServeHTTP(result, request)
		var response struct {
			Data enrollment.AccountCheck `json:"data"`
		}
		if result.Code != expectedStatus || json.Unmarshal(result.Body.Bytes(), &response) != nil || response.Data.Issues == nil {
			t.Fatalf("unexpected check response %d %s", result.Code, result.Body.String())
		}

		return response.Data.Issues
	}

	issues := check(`{"platform_accounts":{"dy":["valid","missing"],"xhs":["missing"]}}`, http.StatusOK)
	if len(issues) != 2 || issues[0].Platform != enum.PlatformDouyin || issues[0].Index != 1 ||
		issues[1].Platform != enum.PlatformXiaohongshu || issues[1].Index != 0 {
		t.Fatalf("incorrect field errors: %+v", issues)
	}

	issues = check(`{"platform_accounts":{"dy":["missing"],"xhs":["unavailable"]}}`, http.StatusServiceUnavailable)
	if len(issues) != 2 || issues[0].Platform != enum.PlatformDouyin || !strings.Contains(issues[0].Message, "未找到") ||
		issues[1].Platform != enum.PlatformXiaohongshu || !strings.Contains(issues[1].Message, "重试") {
		t.Fatalf("partial outage hid individual account results: %+v", issues)
	}

	if issues := check(`{"platform_accounts":{"dy":["valid"],"xhs":["corrected"]}}`, http.StatusOK); len(issues) != 0 {
		t.Fatalf("corrected accounts rejected: %+v", issues)
	}

	count, err := services.Client.DistributionAccount.Query().Count(ctx)
	if err != nil || count != 0 {
		t.Fatalf("account check wrote bindings: %d, %v", count, err)
	}
}
