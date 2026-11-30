package tos

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
	sdk "github.com/volcengine/ve-tos-golang-sdk/v2/tos"
)

type previewWorkflows struct {
	bucket   string
	endpoint string
	signer   *sdk.SignV4
	client   *http.Client
	mu       sync.Mutex
	expires  time.Time
	records  map[string]enum.VideoPreviewState
}

func newPreviewWorkflows(storage config.ObjectStorage) *previewWorkflows {
	return &previewWorkflows{
		bucket:   storage.Bucket,
		endpoint: storage.Endpoint,
		signer:   sdk.NewSignV4(sdk.NewStaticCredentials(storage.AccessKey, storage.SecretKey), storage.Region),
		client: &http.Client{
			Timeout:       4 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (workflows *previewWorkflows) status(ctx context.Context, source objectstore.Reference, uploadedAt time.Time) enum.VideoPreviewState {
	if source.Bucket == workflows.bucket {
		workflows.mu.Lock()
		defer workflows.mu.Unlock()
		if time.Now().After(workflows.expires) && ctx.Err() == nil {
			records, ttl := workflows.recent(ctx)
			workflows.records = records
			workflows.expires = time.Now().Add(ttl)
		}

		if state := workflows.records[source.Key]; state != "" {
			return state
		}
	}

	// A new upload can precede its execution record. Buckets with object-only
	// permissions also take this path until the output becomes readable.
	if time.Since(uploadedAt) < 10*time.Minute {
		return enum.PreviewRunning
	}

	return enum.PreviewDelayed
}

type workflowList struct {
	Items []struct {
		Object string
		State  string
		Tasks  []struct {
			Type string
		}
	}
}

func (workflows *previewWorkflows) recent(ctx context.Context) (map[string]enum.VideoPreviewState, time.Duration) {
	endpoint, err := url.Parse(workflows.endpoint)
	if err != nil {
		return nil, time.Minute
	}

	endpoint.Host = workflows.bucket + "." + endpoint.Host
	endpoint.Path = "/"
	query := url.Values{
		"workflow_execution": {""},
		"order_by_time":      {"desc"},
		"page_size":          {"100"},
	}
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, time.Minute
	}

	request.Header = workflows.signer.SignHeader(&sdk.Request{
		Method: request.Method,
		Host:   endpoint.Host,
		Path:   endpoint.Path,
		Query:  query,
		Header: request.Header,
	})
	response, err := workflows.client.Do(request)
	if err != nil {
		return nil, 3 * time.Second
	}

	defer response.Body.Close()
	if response.StatusCode == http.StatusForbidden {
		return nil, time.Minute
	}

	var list workflowList
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&list) != nil {
		return nil, 3 * time.Second
	}

	return list.previewStates(), 3 * time.Second
}

func (list workflowList) previewStates() map[string]enum.VideoPreviewState {
	records := make(map[string]enum.VideoPreviewState)
	for _, job := range list.Items {
		if _, seen := records[job.Object]; seen {
			continue
		}

		for _, task := range job.Tasks {
			if !strings.EqualFold(task.Type, "Transcode") && !strings.EqualFold(task.Type, "VideoTranscode") {
				continue
			}

			switch strings.ToLower(job.State) {
			case "running":
				records[job.Object] = enum.PreviewRunning
			case "failed", "cancel", "canceled", "cancelled":
				records[job.Object] = enum.PreviewFailed
			default:
				// Only a readable output enables playback, including after success.
				records[job.Object] = enum.PreviewDelayed
			}

			break
		}
	}

	return records
}
