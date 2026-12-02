package submission

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"testing"
)

func TestAppealOnlyForUnpaidInvisibleApprovedLink(t *testing.T) {
	for _, sample := range []struct {
		row  ent.Submission
		want bool
	}{
		{ent.Submission{Status: enum.SubmissionRejected}, false},
		{ent.Submission{Status: enum.SubmissionInvalid,
			TrafficLimited: true}, false},
		{ent.Submission{Status: enum.SubmissionApproved,
			Visibility: enum.VisibilityUnavailable}, true},
		{ent.Submission{Status: enum.SubmissionApproved,
			Visibility: enum.VisibilityUnknown}, false},
		{ent.Submission{Status: enum.SubmissionApproved,
			Visibility:   enum.VisibilityUnavailable,
			SettlementID: "paid"}, false},
	} {
		if acceptsAppeal(&sample.row) != sample.want {
			t.Errorf("status %s visibility %s: want %t", sample.row.Status, sample.row.Visibility, sample.want)
		}
	}
}
