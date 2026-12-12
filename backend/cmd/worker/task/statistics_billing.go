package task

import (
	"context"
	"errors"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/publicationmetriccall"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"github.com/riverqueue/river"
)

// Allow a minute for the paid request and independent deadlines for the free receipt and result.
func (*statisticsItemWorker) Timeout(*river.Job[statisticsItem]) time.Duration {
	return 5 * time.Minute
}

func (w *statisticsItemWorker) collectMetrics(ctx context.Context, job *river.Job[statisticsItem], platform enum.Platform, link, digest string) (*ent.PublicationMetricCall, okdata.Metrics, error) {
	var metrics okdata.Metrics
	item := job.Args
	key := "stats-" + item.Day + "-" + item.ID + "-" + digest[:12]
	if item.Views {
		key += "-views"
	}

	calls := w.services.Client.PublicationMetricCall
	call, err := calls.Query().Where(publicationmetriccall.CallKeyEQ(key)).Only(ctx)
	send := false
	if ent.IsNotFound(err) {
		req, err := okdata.PrepareMetricRequest(ctx, platform, link, key, item.Views)
		if err != nil {
			return nil, metrics, err
		}
		// Commit the exact request identity before contacting the paid endpoint.
		call, err = calls.Create().
			SetPublicationID(item.ID).
			SetLinkDigest(digest).
			SetViews(item.Views).
			SetCallKey(key).
			SetNoteID(req.NoteID).
			SetState(enum.MetricCallChecking).
			Save(ctx)
		if err != nil {
			return nil, metrics, err
		}

		send = job.Attempt == 1 || item.LinkDigest != ""
	} else if err != nil {
		return nil, metrics, err
	} else {
		switch call.State {
		case enum.MetricCallRetryable:
			if time.Since(call.CreatedAt) >= 24*time.Hour {
				return nil, metrics, w.metricFailure(ctx, call, job, okdata.ErrMetricReview)
			}
			if call.RetryAt != nil && time.Now().Before(*call.RetryAt) {
				return nil, metrics, river.JobSnooze(time.Until(*call.RetryAt))
			}
			n, err := calls.Update().
				Where(
					publicationmetriccall.IDEQ(call.ID),
					publicationmetriccall.StateEQ(enum.MetricCallRetryable),
				).
				SetState(enum.MetricCallChecking).
				SetProviderRequestID("").
				ClearRetryAt().
				Save(ctx)
			if err != nil || n == 0 {
				return nil, metrics, err
			}
			send = true
		case enum.MetricCallChecking:
			// A rescued job may have died after the provider took payment.
		default:
			return nil, metrics, nil
		}
	}

	client := okdata.Client{Key: w.services.Config.OKDataAPIKey}
	req := okdata.RestoreMetricRequest(platform, link, key, call.NoteID, item.Views)
	if send {
		metrics, err = client.FetchMetrics(ctx, req)
	} else {
		metrics, err = client.RecoverMetrics(ctx, req, call.ProviderRequestID)
	}

	if err != nil {
		return nil, metrics, w.metricFailure(ctx, call, job, err)
	}

	return call, metrics, nil
}

func (w *statisticsItemWorker) metricFailure(ctx context.Context, call *ent.PublicationMetricCall, job *river.Job[statisticsItem], cause error) error {
	state := enum.MetricCallReview
	switch {
	case errors.Is(cause, okdata.ErrUncharged), errors.Is(cause, okdata.ErrMetricReplay):
		if job.Attempt < job.MaxAttempts && time.Since(call.CreatedAt) < 24*time.Hour {
			state = enum.MetricCallRetryable
		}
	case errors.Is(cause, okdata.ErrMetricChecking):
		if job.Attempt < job.MaxAttempts {
			state = enum.MetricCallChecking
		}
	case !errors.Is(cause, okdata.ErrMetricReview):
		state = enum.MetricCallStopped
	}

	update := w.services.Client.PublicationMetricCall.UpdateOneID(call.ID).SetState(state)
	var failure *okdata.MetricFailure
	if errors.As(cause, &failure) {
		update.SetProviderCode(failure.Code).SetProviderRequestID(failure.RequestID)
		if state == enum.MetricCallRetryable && failure.RetryAfter > time.Minute {
			update.SetRetryAt(time.Now().Add(failure.RetryAfter))
		}
	}

	if err := update.Exec(ctx); err != nil {
		return err
	}

	if state == enum.MetricCallRetryable || state == enum.MetricCallChecking {
		return cause
	}

	if state == enum.MetricCallReview {
		return river.JobCancel(okdata.ErrMetricReview)
	}

	return river.JobCancel(cause)
}
