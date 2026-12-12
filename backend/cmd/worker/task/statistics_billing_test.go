package task

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

type metricTransport func(*http.Request) (*http.Response, error)

func (f metricTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestMetricWorkerKeepsOriginalKeyAndChecksInterruptedCall(t *testing.T) {
	svc := testkit.Service(t, "../../../..")
	svc.Config.OKDataAPIKey = "fixture"
	worker := statisticsItemWorker{services: svc}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	const link = "https://v.douyin.com/example/"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(link)))
	job := river.Job[statisticsItem]{
		JobRow: &rivertype.JobRow{
			Attempt:     1,
			MaxAttempts: 61,
		},
		Args: statisticsItem{
			Day:        "2026-12-11",
			ID:         "fixture",
			LinkDigest: digest,
		},
	}
	var keys []string
	http.DefaultTransport = metricTransport(func(req *http.Request) (*http.Response, error) {
		key := req.Header.Get("Idempotency-Key")
		keys = append(keys, key)
		body := `{"code":"settlement_unknown","charged":null}`
		status := 500
		if len(keys) == 2 {
			status = 200
			body = `{"code":"ok","data":{"item":{"id":"123","metrics":{"likes":7}}}}`
		}

		if len(keys) == 3 {
			if req.URL.Path != "/v1/calls" || req.URL.Query().Get("idempotency_key") != keys[0] {
				t.Fatal("中断后应免费查原调用", req.URL.Path)
			}

			status = 200
			body = `{"code":"ok","data":{"state":"free"}}`
		}

		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})
	ctx := context.Background()
	_, _, err := worker.collectMetrics(ctx, &job, enum.PlatformDouyin, link, digest)
	if !errors.Is(err, okdata.ErrMetricReplay) {
		t.Fatal(err)
	}

	job.Attempt++
	call, metrics, err := worker.collectMetrics(ctx, &job, enum.PlatformDouyin, link, digest)
	if err != nil || call == nil || metrics.Likes == nil || *metrics.Likes != 7 || len(keys) != 2 || keys[0] == "" || keys[1] != keys[0] {
		t.Fatal(keys, metrics, err)
	}
	// Simulate a crash after the HTTP success but before the database transaction.
	job.Attempt++
	_, _, err = worker.collectMetrics(ctx, &job, enum.PlatformDouyin, link, digest)
	if err == nil || !strings.Contains(err.Error(), "待核对") {
		t.Fatal(err)
	}

	mark, err := svc.Client.PublicationMetricCall.Get(ctx, call.ID)
	if err != nil || mark.State != enum.MetricCallReview {
		t.Fatal(mark, err)
	}

	_, _, err = worker.collectMetrics(ctx, &job, enum.PlatformDouyin, link, digest)
	if err != nil || !slices.Equal(keys, []string{keys[0], keys[0], ""}) {
		t.Fatal(keys, err)
	}
}
