package handler

import (
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/integrations/wechatmini"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/invitecode"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

func (h *Handler) invitations(ctx *gin.Context) (rewards.Overview, error) {
	return rewards.Invitations(ctx.Request.Context(), h.services.Client, httpapi.CurrentUser(ctx))
}

func (h *Handler) incentives(ctx *gin.Context) (rewards.Display, error) {
	request := ctx.Request.Context()
	display, err := rewards.Incentives(request, h.services.Client, h.services.Now())
	if err != nil {
		return display, err
	}

	boards := [][]incentive.Rank{display.Board.Hot, display.Board.Volume, display.Board.Quality}
	var ids []string
	for _, board := range boards {
		for _, rank := range board {
			ids = append(ids, rank.UserID)
		}
	}

	if len(ids) == 0 {
		return display, nil
	}

	users, err := h.services.UsersByIDs(request, ids)
	if err != nil {
		return rewards.Display{}, err
	}

	byID := make(map[string]identity.UserDTO, len(users))
	for _, member := range users {
		byID[member.ID] = member
	}

	for _, board := range boards {
		for i := range board {
			member := byID[board[i].UserID]
			board[i].MaskedName = identity.MaskIdentityName(member.CreatorName)
			board[i].MaskedPhone = identity.MaskPhone(member.CreatorPhone)
			board[i].Nickname = board[i].MaskedName
		}
	}

	return display, nil
}

type inviteImage struct {
	Image []byte `json:"image"`
}

func (h *Handler) inviteCode(ctx *gin.Context) (inviteImage, error) {
	verified, err := rewards.CanShare(ctx.Request.Context(), h.services.Client, httpapi.CurrentUser(ctx))
	if err != nil {
		return inviteImage{}, err
	}

	if !verified {
		return inviteImage{}, app.Forbidden("分享前请先完成实名认证")
	}

	cfg := h.services.Config
	scene, err := invitecode.Ensure(ctx.Request.Context(), h.services.Client, httpapi.CurrentUser(ctx))
	if err != nil {
		return inviteImage{}, err
	}

	code, err := wechatmini.NewPhoneClient(cfg.WechatAppID, cfg.WechatAppSecret).InviteCode(ctx.Request.Context(), scene, ctx.Query("version"))
	return inviteImage{code}, err
}
