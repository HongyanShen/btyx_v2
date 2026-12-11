package wechatmini

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestInvitePosterPreservesCaseInWechatScene(t *testing.T) {
	client := NewPhoneClient("test-app", "test-secret")
	client.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/cgi-bin/stable_token":
			body = `{"access_token":"test-token","expires_in":7200}`
		case "/wxa/getwxacodeunlimit":
			var input struct {
				Scene string `json:"scene"`
				Page  string `json:"page"`
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}

			if input.Scene != "aB3z" || input.Page != "pages/home/index" {
				t.Fatalf("wrong invite scene or page: %+v", input)
			}

			body = "\x89PNG\r\n\x1a\n"
		default:
			t.Fatalf("unexpected WeChat path %q", req.URL.Path)
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})
	image, err := client.InviteCode(t.Context(), "aB3z", "develop")
	if err != nil || len(image) == 0 {
		t.Fatalf("海报码生成失败: %v", err)
	}
}
