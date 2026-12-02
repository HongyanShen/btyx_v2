package okdata

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

type accountTransport func(*http.Request) (*http.Response, error)

func (send accountTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return send(req)
}

func TestDouyinAccountChecksMissingSearchHandlesAgainstProfiles(t *testing.T) {
	previous := transport
	t.Cleanup(func() { transport = previous })
	transport = &http.Client{Transport: accountTransport(func(req *http.Request) (*http.Response, error) {
		body := `{"code":"not_found"}`
		if req.URL.Path == "/v1/douyin/users/search" {
			body = `{"code":"ok","data":{"items":[{"id":"profile-1","name":"wanted"},{"id":"profile-2"}]}}`
		} else {
			switch req.URL.Query().Get("id") {
			case "profile-1":
				body = `{"code":"ok","data":{"item":{"id":"profile-1","username":"another","name":"wanted"}}}`
			case "profile-2":
				body = `{"code":"ok","data":{"item":{"id":"profile-2","username":"wanted"}}}`
			}
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	client := Client{Key: "test"}
	got, err := client.Account(context.Background(), enum.PlatformDouyin, "wanted")
	if err != nil || got.ID != "profile-2" || got.Username != "wanted" {
		t.Fatalf("expected verified second profile, got %+v, %v", got, err)
	}

	if _, err := client.Account(context.Background(), enum.PlatformDouyin, "absent"); err == nil {
		t.Fatal("unrelated search results accepted")
	}
}

func TestAccountInputRecognizesPlatformAndRejectsUnrelatedPages(t *testing.T) {
	for _, test := range []struct {
		platform enum.Platform
		value    string
		valid    bool
	}{
		{enum.PlatformDouyin, "抖音主页 https://v.douyin.com/example/ 复制打开", true},
		{enum.PlatformXiaohongshu, "https://www.xiaohongshu.com/user/profile/example", true},
		{enum.PlatformXiaohongshu, "xiaobai_01", true},
		{enum.PlatformDouyin, "https://example.org/user/123", false},
		{enum.PlatformDouyin, "https://www.douyin.com/video/123", false},
		{enum.PlatformDouyin, "https://www.xiaohongshu.com/user/profile/x", false},
	} {
		_, _, err := accountInput(test.platform, test.value)
		if (err == nil) != test.valid {
			t.Errorf("input %q: %v", test.value, err)
		}
	}
}
