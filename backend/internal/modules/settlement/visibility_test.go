package settlement

import (
	"context"
	"errors"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
)

func TestSettlementVisibilityUsesFreshPostEvidence(t *testing.T) {
	for _, sample := range []struct {
		id   string
		err  error
		want enum.Visibility
	}{
		{"post", nil, enum.VisibilityVisible},
		{"", okdata.ErrPostNotFound, enum.VisibilityUnavailable},
		{"", errors.New("rate limited"), enum.VisibilityUnknown},
		{"", nil, enum.VisibilityUnknown},
	} {
		service := Service{LookupPost: func(ctx context.Context, platform enum.Platform, link string) (okdata.Post, error) {
			if platform != enum.PlatformDouyin || link != "https://v.douyin.com/work/" {
				t.Fatal("unexpected lookup")
			}

			return okdata.Post{ID: sample.id}, sample.err
		}}
		if got := service.linkVisibility(t.Context(), enum.PlatformDouyin, "https://v.douyin.com/work/"); got != sample.want {
			t.Errorf("visibility = %s, want %s", got, sample.want)
		}

		if got := service.linkVisibility(t.Context(), enum.PlatformDouyin, "https://example.com/work/"); got != enum.VisibilityUnknown {
			t.Errorf("invalid link: %s", got)
		}
	}
}
