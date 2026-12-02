package main

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"github.com/gin-gonic/gin"
	"math"
	"net/http"
	"time"
)

var appealsRoute = workspacePage{
	Path:     "/traffic-appeals",
	Label:    "结算异常",
	Endpoint: "GET /traffic-appeals",
}

type exceptionRow struct {
	submission.Appeal
	Title        string
	Owner        string
	PlatformName string
	Kind         string
	DetectedAt   *time.Time
	Remaining    int
}
type appealsPage struct {
	Rows         []exceptionRow
	CanReview    bool
	CanFiles     bool
	CanReadLocal bool
	Username     string
	CSRF         string
}

func (admin *admin) loadAppeals(ctx *gin.Context) (*appealsPage, error) {
	request := ctx.Request.Context()
	db := admin.services.Client
	rows, err := submission.AppealRows(request, db, db.TrafficAppeal.Query(), false, admin.services.Now())
	if err != nil {
		return nil, err
	}

	latest := make(map[string]submission.Appeal)
	for _, row := range rows {
		if row.SettlementException {
			if _, exists := latest[row.SubmissionID]; !exists {
				latest[row.SubmissionID] = row
			}
		}
	}

	results, err := admin.services.DB.QueryContext(request, `
 SELECT l.id,v.title,u.id,u.nickname,l.platform,l.exception_at,'分发' FROM submissions l JOIN assignments a ON a.id=l.assignment_id JOIN task_versions v ON v.id=a.version_id JOIN users u ON u.id=a.user_id WHERE l.exception_at IS NOT NULL AND NOT u.deleted
 UNION ALL
 SELECT l.id,t.title,u.id,u.nickname,l.platform,l.exception_at,'创作' FROM creative_links l JOIN creative_works w ON w.id=l.work_id JOIN creative_tasks t ON t.id=w.task_id JOIN users u ON u.id=w.user_id WHERE l.exception_at IS NOT NULL AND NOT u.deleted
 ORDER BY 6 DESC,1`)
	if err != nil {
		return nil, err
	}

	defer results.Close()
	var queue []exceptionRow
	for results.Next() {
		var id, ownerID string
		var platform enum.Platform
		var entry exceptionRow
		if err := results.Scan(&id, &entry.Title, &ownerID, &entry.Owner, &platform, &entry.DetectedAt, &entry.Kind); err != nil {
			return nil, err
		}

		if !canCall(currentOperator(ctx), "GET /users") {
			entry.Owner = ownerID
		}

		entry.PlatformName = platformNames[platform]
		entry.Appeal = latest[id]
		if entry.ReviewDueAt != nil {
			entry.Remaining = int(math.Ceil(entry.ReviewDueAt.Sub(admin.services.Now()).Hours() / 24))
		}

		queue = append(queue, entry)
	}

	if err := results.Err(); err != nil {
		return nil, err
	}

	for _, row := range rows {
		if !row.SettlementException && row.Status == enum.AppealPending {
			entry := exceptionRow{Appeal: row,
				Owner: row.Member,
				Title: "历史审核申诉",
				Kind:  "分发"}
			if row.CreativeWorkID != "" {
				entry.Kind = "创作"
			}

			if row.ReviewDueAt != nil {
				entry.Remaining = int(math.Ceil(row.ReviewDueAt.Sub(admin.services.Now()).Hours() / 24))
			}

			queue = append(queue, entry)
		}
	}

	account := currentOperator(ctx)
	return &appealsPage{
		Rows:         queue,
		CanReview:    canCall(account, "POST /traffic-appeals/:id/review"),
		CanFiles:     canCall(account, "GET /files/:id/download"),
		CanReadLocal: canCall(account, "GET /files/:id"),
		Username:     account.Username,
		CSRF:         csrfToken(sessionToken(ctx)),
	}, nil
}

func (admin *admin) decideAppeal(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, settlementsRoute, "POST /traffic-appeals/:id/review") {
		return
	}

	action := ctx.PostForm("decision")
	if action != "approve" && action != "reject" {
		admin.failure(ctx, http.StatusBadRequest, "请选择审核结果")
		return
	}

	in := submission.AppealDecision{
		Approve: action == "approve",
		Reason:  ctx.PostForm("reason"),
	}
	if err := admin.services.ReviewAppeal(ctx.Request.Context(), currentOperator(ctx).ID, ctx.Param("id"), in); err != nil {
		status, message := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, message)
		return
	}

	redirect(ctx, "/settlements?category=exceptions")
}

func (admin *admin) decideCreativeAppeal(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, settlementsRoute, "POST /traffic-appeals/:id/review") {
		return
	}

	action := ctx.PostForm("decision")
	if action != "approve" && action != "reject" {
		admin.failure(ctx, http.StatusBadRequest, "请选择审核结果")
		return
	}

	in := submission.AppealDecision{
		Approve: action == "approve",
		Reason:  ctx.PostForm("reason"),
	}
	if err := admin.services.Creative.DecideAppeal(ctx.Request.Context(), currentOperator(ctx).ID, ctx.Param("id"), in); err != nil {
		status, message := adminErrorMessage(ctx, err)
		admin.failure(ctx, status, message)
		return
	}

	redirect(ctx, "/settlements?category=exceptions")
}
