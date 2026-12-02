package files

import (
	"context"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
)

func (s *Service) Download(ctx context.Context, userID string, role enum.Role, id string) (DownloadDTO, error) {
	return s.fileTicket(ctx, userID, role, id, false)
}

func (s *Service) Preview(ctx context.Context, userID string, role enum.Role, id string) (DownloadDTO, error) {
	return s.fileTicket(ctx, userID, role, id, true)
}

func (s *Service) fileTicket(ctx context.Context, userID string, role enum.Role, id string, preview bool) (DownloadDTO, error) {
	record, err := s.FileForRead(ctx, userID, role, id)
	if err != nil {
		return DownloadDTO{}, err
	}

	ticket := DownloadDTO{
		Size:      record.Size,
		Storage:   record.Storage,
		Name:      record.Name,
		MediaType: record.MediaType,
	}
	if record.Storage == enum.FileStorageLocal {
		return ticket, nil
	}

	if s.Store == nil {
		return DownloadDTO{}, unavailable("TOS 文件存储尚未配置")
	}

	const lifetime = 5 * time.Minute
	reference := objectstore.Reference{
		Bucket:    record.Bucket,
		Key:       record.ObjectKey,
		VersionID: record.VersionID,
	}
	expiresAt := s.Now().Add(lifetime)
	if preview && record.MediaType == enum.FileMP4 {
		store, ok := s.Store.(objectstore.VideoPreviewer)
		if !ok {
			return DownloadDTO{}, unavailable("暂时无法查询视频转码状态")
		}

		uploadedAt := record.CreatedAt
		if record.VerifiedAt != nil {
			uploadedAt = *record.VerifiedAt
		}

		result, err := store.VideoPreview(ctx, reference, uploadedAt, lifetime)
		if err != nil {
			return DownloadDTO{}, unavailable("暂时无法查询视频转码状态")
		}

		ticket.PreviewState = result.State
		if result.State == enum.PreviewReady {
			ticket.URL = result.URL
			ticket.PosterURL = result.PosterURL
			ticket.ExpiresAt = &expiresAt
		}

		return ticket, nil
	}

	url, err := s.Store.SignDownload(ctx, reference, lifetime)
	if err != nil {
		return DownloadDTO{}, unavailable("暂时无法签发下载地址，请重试")
	}

	ticket.URL = url
	ticket.ExpiresAt = &expiresAt
	return ticket, nil
}
