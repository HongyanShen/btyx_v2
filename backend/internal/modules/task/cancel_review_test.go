package task

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"testing"
	"time"
)

func TestCanCancelApprovedLinkBeforeScreenshot(t *testing.T) {
	now := time.Now()
	policy := MarketingPolicy{DistributionCancel: enum.CancelBeforeScreenshot}
	detail := AssignmentDTO{
		Date:        app.BusinessDay(now),
		Status:      enum.AssignmentPendingSettlement,
		Submissions: []SubmissionDTO{{Status: enum.SubmissionApproved}},
	}
	if !detail.mayCancel(policy, now) {
		t.Fatal("审核通过且尚未交截图应符合已配置的取消节点")
	}

	detail.Submissions[0].Settled = true
	if detail.mayCancel(policy, now) {
		t.Fatal("入账后禁止取消")
	}
}
