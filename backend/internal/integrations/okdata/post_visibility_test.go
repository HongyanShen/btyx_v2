package okdata

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
)

func TestPostNotFoundRequiresExplicitProviderResult(t *testing.T) {
	previous := transport
	t.Cleanup(func() { transport = previous })
	for _, sample := range []struct {
		code    string
		status  int
		missing bool
	}{
		{"not_found", 404, true}, {"not_found", 200, true},
		{"invalid_params", 400, false}, {"unknown_route", 404, false},
		{"upstream_busy", 503, false}, {"not_found", 503, false},
		{"unauthorized", 401, false}, {"rate_limited", 429, false},
	} {
		transport = &http.Client{Transport: accountTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: sample.status,
				Body:       io.NopCloser(strings.NewReader(`{"code":"` + sample.code + `"}`)),
			}, nil
		})}
		_, err := (Client{Key: "test"}).Post(context.Background(), enum.PlatformDouyin, "https://v.douyin.com/test/")
		if err == nil || errors.Is(err, ErrPostNotFound) != sample.missing {
			t.Errorf("%s/%d: error %v, want missing=%v", sample.code, sample.status, err, sample.missing)
		}
	}
}

func TestVisibilityLookupOnlyNeedsTheWorkID(t *testing.T) {
	previous := transport
	t.Cleanup(func() { transport = previous })
	transport = &http.Client{Transport: accountTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"ok","data":{"item":{"id":"123"}}}`)),
		}, nil
	})}
	client := Client{Key: "test"}
	const link = "https://www.douyin.com/video/123"
	if post, err := client.FindPost(t.Context(), enum.PlatformDouyin, link); err != nil || post.ID != "123" {
		t.Fatalf("expected visible work, got %v, %v", post, err)
	}

	if _, err := client.Post(t.Context(), enum.PlatformDouyin, link); err == nil {
		t.Fatal("submitting a work still requires its author")
	}
}

func TestStatisticsRetriesOnlyExplicitlyUnchargedRequests(t *testing.T) {
	previous := transport
	t.Cleanup(func() { transport = previous })
	for _, sample := range []struct {
		payload string
		retry   bool
	}{
		{`{"code":"upstream_failed","charged":false}`, true},
		{`{"code":"upstream_failed","charged":true}`, false},
		{`{"code":"upstream_failed"}`, false},
	} {
		transport = &http.Client{Transport: accountTransport(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path != "/v1/douyin/videos/metrics" || req.Header.Get("Idempotency-Key") != "stats-fixture" {
				t.Fatal("missing playback endpoint or stable billing key")
			}

			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(strings.NewReader(sample.payload)),
			}, nil
		})}
		_, err := (Client{Key: "test"}).PublicationMetrics(t.Context(), enum.PlatformDouyin, "https://v.douyin.com/stats/", "stats-fixture", true)
		if err == nil || errors.Is(err, ErrUncharged) != sample.retry {
			t.Fatalf("%s: unexpected retry decision %v", sample.payload, err)
		}
	}
}
