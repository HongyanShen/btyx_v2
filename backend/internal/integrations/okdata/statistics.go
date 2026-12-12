package okdata

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/shopspring/decimal"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

var ErrMetricReview = errors.New("采集扣费或结果待核对")
var ErrMetricReplay = errors.New("可用原幂等键取回结果")
var ErrMetricChecking = errors.New("原调用仍在处理中")
var ErrMetricCharged = errors.New("本次已扣费，未取得数据")

type MetricFailure struct {
	Reason     error
	Code       string
	RequestID  string
	RetryAfter time.Duration
}

func (f *MetricFailure) Error() string {
	return f.Reason.Error()
}

func (f *MetricFailure) Unwrap() error {
	return f.Reason
}

type MetricRequest struct {
	Path   string
	Key    string
	NoteID string
	Link   string
}

func PrepareMetricRequest(ctx context.Context, platform enum.Platform, link, key string, views bool) (MetricRequest, error) {
	req := MetricRequest{
		Key:  key,
		Link: link,
	}
	switch platform {
	case enum.PlatformXiaohongshu:
		id, _, err := noteLookup(ctx, link)
		if err != nil {
			return req, err
		}
		req.NoteID = id
	case enum.PlatformDouyin:
	default:
		return req, app.Invalid("请选择发布平台")
	}

	return RestoreMetricRequest(platform, link, key, req.NoteID, views), nil
}

func RestoreMetricRequest(platform enum.Platform, link, key, noteID string, views bool) MetricRequest {
	req := MetricRequest{
		Key:    key,
		Link:   link,
		NoteID: noteID,
		Path:   "douyin/videos/get",
	}
	if platform == enum.PlatformXiaohongshu {
		req.Path = "xiaohongshu/notes/get"
		if noteID != "" {
			req.Key += "-note-" + noteID
		}
	} else if views {
		req.Path = "douyin/videos/metrics"
	}

	return req
}

type metricResponse[T any] struct {
	Code       string `json:"code"`
	RequestID  string `json:"request_id"`
	Data       T      `json:"data"`
	Charged    *bool  `json:"charged"`
	Retry      string `json:"retry"`
	RetryAfter int    `json:"retry_after_seconds"`
}

func metricGET[T any](ctx context.Context, c Client, path string, query url.Values, key string) (metricResponse[T], int, error) {
	var body metricResponse[T]
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	target := "https://api.okdata.online/v1/" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return body, 0, err
	}

	req.Header.Set("Authorization", "Bearer "+c.Key)
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}

	res, err := transport.Do(req)
	if err != nil {
		return body, 0, err
	}

	defer res.Body.Close()
	err = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&body)
	if body.RequestID == "" {
		body.RequestID = res.Header.Get("X-Request-ID")
	}

	if seconds, parseErr := strconv.Atoi(res.Header.Get("Retry-After")); parseErr == nil {
		body.RetryAfter = max(seconds, body.RetryAfter)
	}

	return body, res.StatusCode, err
}

type metricPost struct {
	Item Post `json:"item"`
}

func (req MetricRequest) result(item Post, id string) (Metrics, error) {
	if item.ID == "" || req.NoteID != "" && item.ID != req.NoteID {
		return Metrics{}, ErrMetricReview
	}

	item.Metrics.RequestID = id
	return item.Metrics, nil
}

func (c Client) PublicationMetrics(ctx context.Context, platform enum.Platform, link, key string, views bool) (Metrics, error) {
	req, err := PrepareMetricRequest(ctx, platform, link, key, views)
	if err != nil {
		return Metrics{}, err
	}

	return c.FetchMetrics(ctx, req)
}

func (c Client) FetchMetrics(ctx context.Context, req MetricRequest) (Metrics, error) {
	if c.Key == "" {
		return Metrics{}, app.Invalid("OKData 尚未配置")
	}

	query := url.Values{"url": {req.Link}}
	if req.NoteID != "" {
		query = url.Values{"id": {req.NoteID}}
	}

	reply, status, err := metricGET[metricPost](ctx, c, req.Path, query, req.Key)
	if err != nil {
		return c.RecoverMetrics(ctx, req, reply.RequestID)
	}

	if status == http.StatusOK && reply.Code == "ok" {
		return req.result(reply.Data.Item, reply.RequestID)
	}

	failure := &MetricFailure{
		Reason:     ErrMetricReview,
		Code:       reply.Code,
		RequestID:  reply.RequestID,
		RetryAfter: metricDelay(reply.RetryAfter),
	}
	switch {
	case reply.Code == "call_in_progress":
		return c.RecoverMetrics(ctx, req, "")
	case reply.Code == "timeout":
		metrics, checkErr := c.RecoverMetrics(ctx, req, reply.RequestID)
		if errors.Is(checkErr, ErrUncharged) && (reply.Charged != nil && *reply.Charged || reply.Retry == "no" || reply.Retry == "after_fix") {
			return Metrics{}, failure
		}

		return metrics, checkErr
	case reply.Code == "settlement_unknown" && reply.Charged == nil:
		failure.Reason = ErrMetricReplay
	case reply.Charged != nil && *reply.Charged:
		failure.Reason = ErrMetricCharged
	case reply.Retry == "no" || reply.Retry == "after_fix" || reply.Code == "invalid_params" || reply.Code == "not_found" || reply.Code == "idempotency_conflict":
		failure.Reason = unavailable
	case reply.Charged != nil && !*reply.Charged && (reply.Retry == "yes" || status >= 500 || status == 429):
		failure.Reason = ErrUncharged
	default:
		return c.RecoverMetrics(ctx, req, reply.RequestID)
	}

	return Metrics{}, failure
}

func metricDelay(seconds int) time.Duration {
	return time.Duration(min(max(seconds, 0), 86400)) * time.Second
}

var providerID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type callStanding struct {
	State     string `json:"state"`
	RequestID string `json:"request_id"`
}

type callReceipt struct {
	Status       string          `json:"status"`
	Charged      json.RawMessage `json:"charged"`
	ResultStatus string          `json:"result_status"`
	ErrorCode    string          `json:"error_code"`
}

// RecoverMetrics uses only the two free receipt endpoints and the saved result.
func (c Client) RecoverMetrics(ctx context.Context, req MetricRequest, id string) (Metrics, error) {
	failure := &MetricFailure{
		Reason:    ErrMetricReview,
		RequestID: id,
	}
	if id == "" {
		standing, status, err := metricGET[callStanding](ctx, c, "calls", url.Values{"idempotency_key": {req.Key}}, "")
		if err != nil || status != 200 || standing.Code != "ok" {
			return Metrics{}, failure
		}

		id = standing.Data.RequestID
		failure.RequestID = id
		switch standing.Data.State {
		case "in_progress":
			failure.Reason = ErrMetricChecking
			return Metrics{}, failure
		case "settled":
			return c.savedMetrics(ctx, req, id)
		case "failed", "retryable":
		default:
			return Metrics{}, failure
		}
	}

	if !providerID.MatchString(id) {
		return Metrics{}, failure
	}

	receipt, status, err := metricGET[callReceipt](ctx, c, "calls/"+id, nil, "")
	if err != nil || status != 200 || receipt.Code != "ok" {
		return Metrics{}, failure
	}

	bill := receipt.Data
	failure.Code = bill.ErrorCode
	var amount decimal.Decimal
	knownAmount := len(bill.Charged) > 0 && string(bill.Charged) != "null" && json.Unmarshal(bill.Charged, &amount) == nil
	switch bill.Status {
	case "in_progress":
		failure.Reason = ErrMetricChecking
	case "released":
		if knownAmount && amount.IsZero() {
			switch bill.ErrorCode {
			case "invalid_params", "not_found", "idempotency_conflict", "unauthorized", "forbidden", "insufficient_balance":
				failure.Reason = unavailable
			default:
				failure.Reason = ErrUncharged
			}
		}
	case "settled":
		if bill.ResultStatus == "failed" && knownAmount && amount.IsPositive() {
			failure.Reason = ErrMetricCharged
		} else {
			return c.savedMetrics(ctx, req, id)
		}
	}

	return Metrics{}, failure
}

func (c Client) savedMetrics(ctx context.Context, req MetricRequest, id string) (Metrics, error) {
	failure := &MetricFailure{
		Reason:    ErrMetricReview,
		RequestID: id,
	}
	if !providerID.MatchString(id) {
		return Metrics{}, failure
	}

	result, status, err := metricGET[metricPost](ctx, c, "calls/"+id+"/result", nil, "")
	if err != nil || status != 200 || result.Code != "ok" {
		return Metrics{}, failure
	}

	return req.result(result.Data.Item, id)
}
