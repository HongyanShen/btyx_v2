package httpx

import (
	"errors"
	"net/http"

	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"github.com/gin-gonic/gin"
)

type Envelope[T any] struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data T      `json:"data"`
}

// AuditFailureMessage holds only the public error message intended for the caller.
const AuditFailureMessage = "audit_failure_message"

func Abort(ctx *gin.Context, status int, message string) {
	ctx.Set(AuditFailureMessage, message)
	ctx.AbortWithStatusJSON(status, Envelope[*NoData]{
		Code: status,
		Msg:  message,
		Data: nil,
	})
}

func Respond[T any](ctx *gin.Context, data T) {
	ctx.JSON(http.StatusOK, Envelope[T]{
		Code: 0,
		Msg:  "",
		Data: data,
	})
}

func RespondError(ctx *gin.Context, err error) {
	var businessError *app.Error
	if errors.As(err, &businessError) {
		ctx.Set(AuditFailureMessage, businessError.Message)
		logging.Warn(ctx.Request.Context()).
			Int("status", businessError.Status).
			Str("error_code", string(businessError.Code)).
			Msg("business request rejected")

		var details any
		var public interface{ PublicErrorData() any }
		if errors.As(err, &public) {
			details = public.PublicErrorData()
		}

		ctx.JSON(businessError.Status, Envelope[any]{
			Code: businessError.Status,
			Msg:  businessError.Message,
			Data: details,
		})

		return
	}

	_ = ctx.Error(err)
	logging.Error(ctx.Request.Context(), err).Msg("http request failed")

	ctx.JSON(http.StatusInternalServerError, Envelope[*NoData]{
		Code: http.StatusInternalServerError,
		Msg:  "服务暂时不可用，请稍后重试",
		Data: nil,
	})
}
