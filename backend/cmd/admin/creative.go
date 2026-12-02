package main

import (
	"baituber.cn/yanxuan/v2/ent/tasknumbercounter"
	"context"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/creativework"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

var creativeTasksRoute = workspacePage{
	Path:     "/creative/tasks",
	Label:    "创作任务",
	Endpoint: "GET /creative/tasks",
}
var creativeWorksRoute = workspacePage{
	Path:     "/creative/works",
	Label:    "创作作品审核",
	Endpoint: "GET /creative/works",
}

type creativeTaskRow struct {
	creative.TaskDTO
	Claimed      int
	MaxRewardFen string
}

type creativePage struct {
	Projects      []string
	Appeals       []submission.Appeal
	CSRF          string
	ByTask        bool
	CanViewWorks  bool
	Names         map[string]string
	Tasks         []creativeTaskRow
	DailyLimit    int
	PriceYuan     string
	Start         string
	End           string
	RewardStart   string
	RewardEnd     string
	Works         []creative.WorkDTO
	ReviewRows    []creativeReviewRow
	Counts        map[string]int
	Evidence      bool
	Demo          bool
	Filter        string
	Reviewing     bool
	CanCreate     bool
	CanVisibility bool
	CanReview     bool
	CanAward      bool
	CanFiles      bool
	CanReadLocal  bool
	Username      string
	CanUpload     bool
}

func (admin *admin) loadCreative(ctx *gin.Context, path string) (*creativePage, error) {
	account := currentOperator(ctx)
	page := &creativePage{
		CSRF:          csrfToken(sessionToken(ctx)),
		CanViewWorks:  canCall(account, creativeWorksRoute.Endpoint) && canViewPage(account, creativeWorksRoute),
		Reviewing:     path == creativeWorksRoute.Path,
		Demo:          admin.services.Config.Demo,
		Username:      account.Username,
		CanReadLocal:  canCall(account, "GET /files/:id"),
		CanFiles:      canCall(account, "GET /files/:id/download"),
		CanUpload:     canCall(account, "POST /files/uploads") && canCall(account, "POST /files/:id/complete"),
		CanCreate:     canCall(account, "POST /creative/tasks"),
		CanVisibility: canCall(account, "POST /creative/tasks/:id/visibility"),
		CanReview:     canCall(account, "POST /creative/works/:id/review"),
		CanAward:      canCall(account, "POST /creative/works/:id/award"),
	}
	if page.CanCreate && path == creativeTasksRoute.Path {
		names, err := admin.services.Client.TaskNumberCounter.Query().Where(tasknumbercounter.NameHasPrefix("project:")).Order(ent.Asc(tasknumbercounter.FieldName)).Select(tasknumbercounter.FieldName).Strings(ctx.Request.Context())
		if err != nil {
			return nil, err
		}

		for _, name := range names {
			page.Projects = append(page.Projects, strings.TrimPrefix(name, "project:"))
		}
	}

	var err error
	if taskID := ctx.Query("task"); page.Reviewing && taskID != "" {
		page.ByTask = true
		err = admin.loadTaskParticipants(ctx.Request.Context(), page, taskID)
	} else if page.Reviewing {
		err = admin.loadCreativeReviews(ctx.Request.Context(), page, ctx.Query("state"))
	} else {
		err = admin.loadCreativeTasks(ctx.Request.Context(), page)
	}

	return page, err
}

func (admin *admin) loadTaskParticipants(ctx context.Context, page *creativePage, taskID string) error {
	works, err := admin.services.Creative.WorksForTask(ctx, taskID)
	if err != nil {
		return err
	}

	page.Works = works
	ids := make([]string, 0, len(works))
	for _, work := range works {
		ids = append(ids, work.UserID)
	}

	members, err := admin.services.Client.User.Query().Where(user.IDIn(ids...)).Select(user.FieldID, user.FieldNickname).All(ctx)
	if err != nil {
		return err
	}

	page.Names = make(map[string]string, len(members))
	for _, member := range members {
		page.Names[member.ID] = member.Nickname
	}

	return nil
}

func (admin *admin) loadCreativeTasks(ctx context.Context, page *creativePage) error {
	policy, err := task.LoadMarketingPolicy(ctx, admin.services.Client)
	if err != nil {
		return err
	}

	page.DailyLimit = policy.CreativeLimit
	page.PriceYuan = policy.PriceFen.Shift(-2).String()
	now := admin.services.Now().In(beijing)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijing)
	const layout = "2006-01-02T15:04"
	page.Start = start.Format(layout)
	page.End = start.AddDate(0, 0, 13).Add(23*time.Hour + 59*time.Minute).Format(layout)
	page.RewardStart = start.AddDate(0, 0, 17).Format(layout)
	page.RewardEnd = start.AddDate(0, 0, 19).Add(23*time.Hour + 59*time.Minute).Format(layout)

	tasks, err := admin.services.Creative.Tasks(ctx, false)
	if err != nil {
		return err
	}

	var counts []struct {
		TaskID string `json:"task_id"`
		Count  int    `json:"count"`
	}
	err = admin.services.Client.CreativeWork.Query().
		Where(creativework.StatusNEQ(enum.CreativeCancelled)).
		GroupBy(creativework.FieldTaskID).
		Aggregate(ent.Count()).
		Scan(ctx, &counts)
	if err != nil {
		return err
	}

	claimed := make(map[string]int, len(counts))
	for _, row := range counts {
		claimed[row.TaskID] = row.Count
	}

	for _, t := range tasks {
		highest := decimal.Zero
		for _, tier := range t.Tiers {
			highest = decimal.Max(highest, decimal.RequireFromString(tier.RewardFen))
		}

		page.Tasks = append(page.Tasks, creativeTaskRow{
			TaskDTO:      t,
			Claimed:      claimed[t.ID],
			MaxRewardFen: highest.String(),
		})
	}

	return nil
}

func creativeStatus(value enum.CreativeWorkStatus) string {
	switch value {
	case enum.CreativeCancelled:
		return "已取消"
	case enum.CreativeDraft:
		return "已领取"
	case enum.CreativePending:
		return "待审作品"
	case enum.CreativeRejected:
		return "已驳回"
	case enum.CreativeApproved:
		return "可发布"
	case enum.CreativeLinked:
		return "待核点赞"
	case enum.CreativeRewarded:
		return "奖励已核定"
	}

	return "—"
}
