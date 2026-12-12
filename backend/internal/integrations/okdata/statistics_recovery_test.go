package okdata

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMetricRecoveryBillingDecisions(t *testing.T) {
	previous := transport
	t.Cleanup(func() { transport = previous })
	const lookup = "/v1/calls"
	const receipt = "/v1/calls/original"
	const paid = "/v1/douyin/videos/get"
	for _, sample := range []struct {
		name     string
		response string
		standing string
		bill     string
		want     error
		paths    []string
	}{
		{"safe replay", `{"code":"settlement_unknown","charged":null}`, "", "", ErrMetricReplay, []string{paid}},
		{"charged error", `{"code":"fetch_failed","charged":true}`, "", "", ErrMetricCharged, []string{paid}},
		{"non retryable", `{"code":"invalid_params","charged":false,"retry":"after_fix"}`, "", "", unavailable, []string{paid}},
		{"unresolved timeout", "", "free", "", ErrMetricReview, []string{paid, lookup}},
		{"still running", "", "in_progress", "", ErrMetricChecking, []string{paid, lookup}},
		{"refunded", `{"code":"timeout","request_id":"original"}`, "", `{"status":"released","charged":"0.000"}`, ErrUncharged, []string{paid, receipt}},
		{"ambiguous receipt", `{"code":"timeout","request_id":"original"}`, "", `{"status":"released","charged":null}`, ErrMetricReview, []string{paid, receipt}},
		{"timeout with conflicting receipt", `{"code":"timeout","request_id":"original","charged":false}`, "", `{"status":"settled","charged":"0.0025","result_status":"failed"}`, ErrMetricCharged, []string{paid, receipt}},
	} {
		t.Run(sample.name, func(t *testing.T) {
			var paths []string
			transport = &http.Client{Transport: accountTransport(func(req *http.Request) (*http.Response, error) {
				paths = append(paths, req.URL.Path)
				body := sample.response
				status := 500
				switch req.URL.Path {
				case paid:
					if req.Header.Get("Idempotency-Key") != "original-key" {
						t.Fatal("lost billing key")
					}
					if body == "" {
						return nil, context.DeadlineExceeded
					}
				case lookup:
					status = 200
					body = `{"code":"ok","data":{"state":"` + sample.standing + `","request_id":"original"}}`
				case receipt:
					status = 200
					body = `{"code":"ok","data":` + sample.bill + `}`
				default:
					t.Fatal(req.URL.Path)
				}

				return &http.Response{
					StatusCode: status,
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			})}
			_, err := (Client{Key: "fixture"}).FetchMetrics(t.Context(), MetricRequest{
				Path: "douyin/videos/get",
				Key:  "original-key",
				Link: "https://v.douyin.com/fixture/",
			})
			if !errors.Is(err, sample.want) || !slices.Equal(paths, sample.paths) {
				t.Fatalf("got %v requests %v", err, paths)
			}
		})
	}
}

func TestMetricRetryUsesProviderDelay(t *testing.T) {
	previous := transport
	t.Cleanup(func() { transport = previous })
	transport = &http.Client{Transport: accountTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 429,
			Header:     http.Header{"Retry-After": {"180"}},
			Body:       io.NopCloser(strings.NewReader(`{"code":"rate_limited","charged":false,"retry":"yes","retry_after_seconds":90}`)),
		}, nil
	})}
	_, err := (Client{Key: "fixture"}).FetchMetrics(t.Context(), MetricRequest{Key: "original-key"})
	var failure *MetricFailure
	if !errors.As(err, &failure) || failure.RetryAfter != 3*time.Minute || !errors.Is(err, ErrUncharged) {
		t.Fatal(err)
	}
}
