package business

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/ent/invitation"
)

type inviteLoginExchange struct{}

func (inviteLoginExchange) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"openid":"fixture-invitee"}`)),
	}, nil
}

func TestInviteCodeBindsOnlyOnFirstWechatRegistration(t *testing.T) {
	s := testService(t)
	ctx := t.Context()
	first, err := s.DemoLogin(ctx, "first-host")
	if err != nil {
		t.Fatal(err)
	}

	second, err := s.DemoLogin(ctx, "second-host")
	if err != nil {
		t.Fatal(err)
	}

	transport := http.DefaultTransport
	http.DefaultTransport = inviteLoginExchange{}
	t.Cleanup(func() {
		http.DefaultTransport = transport
	})
	s.Config.WechatAppID = "test"
	s.Config.WechatAppSecret = "test"
	var invitee string
	for _, host := range []string{first.UserID, second.UserID} {
		code, err := s.Client.UserInviteCode.Get(ctx, host)
		if err != nil {
			t.Fatal(err)
		}

		login, err := s.LoginWechat(ctx, "test-login", code.Code)
		if err != nil {
			t.Fatal(err)
		}

		if invitee != "" && login.UserID != invitee {
			t.Fatal("再次登录产生了新账号")
		}

		invitee = login.UserID
	}

	link, err := s.Client.Invitation.Query().Where(invitation.InviteeIDEQ(invitee)).Only(ctx)
	if err != nil || link.InviterID != first.UserID {
		t.Fatalf("首次邀请绑定错误: %v, %v", link, err)
	}
}
