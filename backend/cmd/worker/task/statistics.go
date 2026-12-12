package task

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"baituber.cn/yanxuan/v2/internal/business"
	"baituber.cn/yanxuan/v2/internal/domain/enum"

	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"github.com/riverqueue/river"
)

type statisticsSchedule struct{}

func (statisticsSchedule) Next(current time.Time) time.Time {
	local := app.BeijingTime(current)
	next := time.Date(local.Year(), local.Month(), local.Day(), 3, 17, 0, 0, local.Location())
	if !next.After(local) {
		return next.AddDate(0, 0, 1)
	}

	return next
}

type statisticsBatch struct {
	Day string `json:"day"`
}

func (statisticsBatch) Kind() string {
	return "publication_metrics_batch"
}

type statisticsItem struct {
	Day        string `json:"day"`
	ID         string `json:"id"`
	Creative   bool   `json:"creative"`
	Views      bool   `json:"views"`
	LinkDigest string `json:"link_digest,omitempty"`
}

func (statisticsItem) Kind() string {
	return "publication_metrics_item"
}

const distributionOpen = ` FROM submissions s JOIN assignments a ON a.id=s.assignment_id
	WHERE s.settlement_id='' AND NOT a.member_cancelled AND s.status<>'invalid' AND s.url<>'' `
const creativeOpen = ` FROM creative_links s JOIN creative_works w ON w.id=s.work_id
	WHERE w.status<>'cancelled' AND s.url<>'' AND (NOT EXISTS (SELECT 1 FROM creative_earnings e WHERE e.work_id=w.id AND e.batch_id<>'') OR EXISTS (SELECT 1 FROM creative_earnings e WHERE e.work_id=w.id AND e.batch_id='')) `

type statisticsBatchWorker struct {
	river.WorkerDefaults[statisticsBatch]
	services *business.Service
}

func (w *statisticsBatchWorker) Work(ctx context.Context, job *river.Job[statisticsBatch]) error {
	rows, err := w.services.DB.QueryContext(ctx, "SELECT s.id,s.platform,false,s.url"+distributionOpen+" UNION ALL SELECT s.id,s.platform,true,s.url"+creativeOpen)
	if err != nil {
		return err
	}

	defer rows.Close()
	var jobs []river.InsertManyParams
	for rows.Next() {
		var item statisticsItem
		var platform enum.Platform
		var link string
		if err := rows.Scan(&item.ID, &platform, &item.Creative, &link); err != nil {
			return err
		}

		item.Day = job.Args.Day
		item.LinkDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(link)))
		opts := &river.InsertOpts{
			MaxAttempts: 61,
			UniqueOpts:  river.UniqueOpts{ByArgs: true},
		}
		jobs = append(jobs, river.InsertManyParams{
			Args:       item,
			InsertOpts: opts,
		})
		if platform == enum.PlatformDouyin {
			item.Views = true
			jobs = append(jobs, river.InsertManyParams{
				Args:       item,
				InsertOpts: opts,
			})
		}
	}

	if err := rows.Err(); err != nil {
		return err
	}

	if len(jobs) == 0 {
		return nil
	}

	_, err = river.ClientFromContext[*sql.Tx](ctx).InsertMany(ctx, jobs)
	return err
}

type statisticsItemWorker struct {
	river.WorkerDefaults[statisticsItem]
	services *business.Service
}

func (w *statisticsItemWorker) NextRetry(*river.Job[statisticsItem]) time.Time {
	return time.Now().Add(time.Minute)
}

func (w *statisticsItemWorker) Work(ctx context.Context, job *river.Job[statisticsItem]) error {
	item := job.Args
	ctx = logging.WithRequestID(ctx, item.ID+"-"+item.Day)
	source, table := distributionOpen, "submissions"
	if item.Creative {
		source, table = creativeOpen, "creative_links"
	}

	var platform enum.Platform
	var link string
	err := w.services.DB.QueryRowContext(ctx, "SELECT s.platform,s.url"+source+" AND s.id=$1", item.ID).Scan(&platform, &link)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(link)))
	if item.LinkDigest != "" && item.LinkDigest != digest {
		return nil
	}

	call, metrics, err := w.collectMetrics(ctx, job, platform, link, digest)
	if err != nil || call == nil {
		return err
	}

	tx, err := w.services.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()
	lock := "SELECT a.id" + source + " AND s.id=$1 FOR UPDATE OF a"
	if item.Creative {
		lock = "SELECT w.id" + source + " AND s.id=$1 FOR UPDATE OF w"
	}

	var owner string
	if err := tx.QueryRowContext(ctx, lock, item.ID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if _, finishErr := tx.ExecContext(ctx, "UPDATE publication_metric_calls SET state=$2,provider_code='no_longer_eligible',updated_at=now() WHERE id=$1", call.ID, enum.MetricCallStopped); finishErr != nil {
				return finishErr
			}

			return tx.Commit()
		}

		return err
	}

	predicate := " WHERE id IN (SELECT s.id" + source + " AND s.id=$1 AND s.url=$2)"
	if item.Views {
		if metrics.Views != nil {
			_, err = tx.ExecContext(ctx, "UPDATE "+table+" SET playback_count=$3"+predicate, item.ID, link, *metrics.Views)
		}
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE "+table+" SET observed_likes=COALESCE($3,observed_likes),observed_comments=COALESCE($4,observed_comments),observed_favorites=COALESCE($5,observed_favorites)"+predicate, item.ID, link, metrics.Likes, metrics.Comments, metrics.Favorites)
	}

	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, "UPDATE publication_metric_calls SET state=$2,updated_at=now(),provider_request_id=$3,provider_code='ok' WHERE id=$1", call.ID, enum.MetricCallCompleted, metrics.RequestID); err != nil {
		return err
	}

	return tx.Commit()
}
