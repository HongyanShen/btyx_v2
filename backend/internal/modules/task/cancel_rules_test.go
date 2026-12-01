package task

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"testing"
)

func TestCancellationUsesRecordedCheckpoints(t *testing.T) {
	cases := []struct {
		point                   enum.CancelPoint
		draft, link, shot, want bool
	}{
		{enum.CancelOff, false, false, false, false},
		{enum.CancelBeforeDraft, false, false, false, true},
		{enum.CancelBeforeDraft, true, false, false, false},
		{enum.CancelBeforeLink, true, false, false, true},
		{enum.CancelBeforeLink, false, true, false, false},
		{enum.CancelBeforeScreenshot, false, true, false, true},
		{enum.CancelBeforeScreenshot, false, true, true, false},
	}
	for _, c := range cases {
		if AllowCancellation(c.point, c.draft, c.link, c.shot) != c.want {
			t.Errorf("incorrect checkpoint decision for %+v", c)
		}
	}
}
