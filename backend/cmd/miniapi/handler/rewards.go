package handler

import (
	"baituber.cn/yanxuan/v2/internal/integrations/wechatmini"
	"baituber.cn/yanxuan/v2/internal/modules/rewards"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

func (h *Handler) invitations(ctx *gin.Context) (rewards.Overview, error) {
	return rewards.Invitations(ctx.Request.Context(), h.services.Client, httpapi.CurrentUser(ctx))
}

func (h *Handler) incentives(ctx *gin.Context) (rewards.Display, error) {
	return rewards.Incentives(ctx.Request.Context(), h.services.Client, h.services.Now())
}

type inviteImage struct {
	Image []byte `json:"image"`
}

func (h *Handler) inviteCode(ctx *gin.Context) (inviteImage, error) {
	cfg := h.services.Config
	code, err := wechatmini.NewPhoneClient(cfg.WechatAppID, cfg.WechatAppSecret).InviteCode(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Query("version"))
	return inviteImage{code}, err
}
