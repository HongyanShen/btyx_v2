package settlement

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"context"
)

// Service owns the settlement use cases. The runtime supplies shared infrastructure.
type Service struct {
	*app.Runtime
	LookupPost func(context.Context, enum.Platform, string) (okdata.Post, error)
}
