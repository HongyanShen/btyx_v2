package settlement

import (
	"context"
	"errors"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
)

func (s *Service) linkVisibility(ctx context.Context, platform enum.Platform, link string) enum.Visibility {
	if _, err := submission.WorkKey(platform, link); err != nil {
		return enum.VisibilityUnknown
	}

	post, err := s.LookupPost(ctx, platform, link)
	if errors.Is(err, okdata.ErrPostNotFound) {
		return enum.VisibilityUnavailable
	}

	if err != nil || post.ID == "" {
		return enum.VisibilityUnknown
	}

	return enum.VisibilityVisible
}
