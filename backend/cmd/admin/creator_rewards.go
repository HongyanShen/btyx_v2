package main

import (
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
)

const creatorRewardsPath = "/creator-rewards"
const publishCreatorPermission = "POST /creator-rewards/publish"
const fulfillCreatorPermission = "POST /creator-rewards/fulfill"

var creatorRewardsRoute = workspacePage{
	Path:     creatorRewardsPath,
	Label:    "创作者激励管理",
	Endpoint: "GET /creator-rewards",
}

type creatorRewardsPage struct {
	Names       map[string]string
	Review      rewards.MonthReview
	Deliveries  []rewards.Delivery
	LastMonth   string
	CSRF        string
	CanPublish  bool
	CanFulfill  bool
	CanSettings bool
}

func (admin *admin) loadCreatorRewards(ctx *gin.Context) (*creatorRewardsPage, error) {
	now := admin.services.Now()
	last := rewards.PreviousMonth(now)
	month := ctx.DefaultQuery("month", last)
	review, err := rewards.ReviewMonth(ctx.Request.Context(), admin.services.Client, month, now)
	if err != nil {
		return nil, err
	}

	deliveries, err := rewards.Deliveries(ctx.Request.Context(), admin.services.Client, month)
	if err != nil {
		return nil, err
	}

	var ids []string
	for _, c := range review.Nominees {
		ids = append(ids, c.ID)
	}

	for _, c := range review.Candidates {
		ids = append(ids, c.ID)
	}

	for _, r := range review.Board.Hot {
		ids = append(ids, r.UserID)
	}

	for _, r := range review.Board.Volume {
		ids = append(ids, r.UserID)
	}

	for _, r := range review.Board.Quality {
		ids = append(ids, r.UserID)
	}

	for i, d := range deliveries {
		switch d.Mode {
		case "hot":
			deliveries[i].Mode = review.Rules.HotName
		case "volume":
			deliveries[i].Mode = review.Rules.VolumeName
		case "quality":
			deliveries[i].Mode = review.Rules.QualityName
		}

		ids = append(ids, d.UserID)
	}

	names, err := admin.creatorIdentities(ctx.Request.Context(), ids)
	if err != nil {
		return nil, err
	}

	account := currentOperator(ctx)
	return &creatorRewardsPage{
		Names:       names,
		Review:      review,
		Deliveries:  deliveries,
		LastMonth:   last,
		CSRF:        csrfToken(sessionToken(ctx)),
		CanPublish:  canCall(account, publishCreatorPermission),
		CanFulfill:  canCall(account, fulfillCreatorPermission),
		CanSettings: canViewPage(account, distributionSettingsRoute) && canCall(account, readDistributionSettings) && canCall(account, "GET /marketing-settings"),
	}, nil
}

func (admin *admin) fulfillCreatorPrize(ctx *gin.Context) {
	if !admin.allowForm(ctx) || !admin.allowPageAction(ctx, creatorRewardsRoute, fulfillCreatorPermission) {
		return
	}

	month := ctx.PostForm("month")
	if len(month) != 7 {
		admin.failure(ctx, http.StatusBadRequest, "月份无效")
		return
	}

	err := rewards.Fulfill(ctx.Request.Context(), admin.services.Runtime, currentOperator(ctx).ID, month, ctx.PostForm("id"))
	admin.rewardResult(ctx, err, creatorRewardsPath+"?month="+url.QueryEscape(month))
}
