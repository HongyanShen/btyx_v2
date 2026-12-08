package task

import (
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
)

// Service owns the task use cases. The runtime supplies shared infrastructure.
type Service struct {
	*app.Runtime
	Thumbnails    objectstore.ThumbnailSigner
	VideoPreviews objectstore.VideoPreviewer
}
