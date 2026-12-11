package handler_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	minihandler "baituber.cn/yanxuan/v2/cmd/miniapi/handler"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/testkit"
)

func TestPublishedIncentivesOnlyExposeMaskedMemberLabels(t *testing.T) {
	s := testkit.Service(t, "../../../..")
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, "board-reader")
	if err != nil {
		t.Fatal(err)
	}

	name, err := s.Encrypt("林小白")
	if err != nil {
		t.Fatal(err)
	}

	phone, err := s.Encrypt("13800001234")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Client.UserVerification.Create().SetUserID(member.UserID).SetNameCipher(name).SetVerifiedAt(s.Now()).OnConflictColumns("user_id").UpdateNewValues().Exec(ctx); err != nil {
		t.Fatal(err)
	}

	if err := s.Client.UserEnrollment.Create().SetUserID(member.UserID).SetStatus(enum.EnrollmentApproved).SetContactPhoneCipher(phone).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	board := incentive.Board{
		Hot: []incentive.Rank{{
			UserID:   member.UserID,
			Nickname: "旧榜原昵称",
		}},
	}
	if err := s.Client.CreatorMonth.Create().SetMonth(rewards.PreviousMonth(s.Now())).SetRules(rewards.Defaults()).SetOperatorID("operator").SetBoard(board).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("GET", "/api/v1/creator-incentives", nil)
	request.Header.Set("Authorization", "Bearer "+member.Token)
	response := httptest.NewRecorder()
	minihandler.NewRouter(s).ServeHTTP(response, request)
	body := response.Body.String()
	if response.Code != 200 || !strings.Contains(body, "林**") || !strings.Contains(body, "138****1234") {
		t.Fatal("已发布的历史榜单应展示脱敏姓名和联系电话")
	}

	for _, private := range []string{"旧榜原昵称", "林小白", "13800001234"} {
		if strings.Contains(body, private) {
			t.Fatal("榜单响应包含完整身份信息或旧昵称")
		}
	}
}
