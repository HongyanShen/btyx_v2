package operations

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/httpx"
	"baituber.cn/yanxuan/v2/internal/transport/httpapi"
	"github.com/gin-gonic/gin"
)

type revokeAssignmentInput struct {
	Reason string `json:"reason"`
}

type reissueAssignmentInput struct {
	TrafficLimited bool          `json:"traffic_limited"`
	Platform       enum.Platform `json:"platform"`
	Reason         string        `json:"reason"`
	KeepPay        bool          `json:"keep_pay"`
}

type reviewSubmissionInput struct {
	Platform    enum.Platform               `json:"platform,omitempty"`
	Revision    int64                       `json:"revision,omitempty"`
	Approved    *bool                       `json:"approved"`
	Reason      string                      `json:"reason"`
	Submissions []submission.ReviewRevision `json:"submissions"`
}

func (handler *Handler) revokeAssignment(ctx *gin.Context, input revokeAssignmentInput) (*httpx.NoData, error) {
	return nil, handler.services.Revoke(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), input.Reason)
}

func (handler *Handler) reviewSubmission(ctx *gin.Context, input reviewSubmissionInput) (*httpx.NoData, error) {
	request := ctx.Request.Context()
	operatorID := httpapi.CurrentUser(ctx)
	assignmentID := ctx.Param("id")
	if input.Approved == nil {
		return nil, app.Invalid("请选择审核结果")
	}

	if input.Submissions != nil {
		if len(input.Submissions) != 1 || input.Platform != "" || input.Revision != 0 {
			return nil, app.Invalid("每次只能审核一个平台")
		}

		input.Platform = input.Submissions[0].Platform
		input.Revision = input.Submissions[0].Revision
	}

	return nil, handler.services.ReviewAtRevision(request, operatorID, assignmentID, submission.ReviewInput{
		Platform: input.Platform,
		Revision: input.Revision,
		Approved: *input.Approved,
		Reason:   input.Reason,
	})
}

func (handler *Handler) reissueAssignment(ctx *gin.Context, input reissueAssignmentInput) (task.AssignmentDTO, error) {
	return handler.services.DecidePlatform(ctx.Request.Context(), httpapi.CurrentUser(ctx), ctx.Param("id"), submission.PlatformFlag{

		Platform: input.Platform,
		Reason:   input.Reason,
		KeepPay:  input.KeepPay,
		Limited:  input.TrafficLimited,
	})
}
