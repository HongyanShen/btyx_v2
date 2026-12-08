package task

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
)

// MaskTaskTitle shows one character at each end, using letters for English titles.
func MaskTaskTitle(value string) string {
	title := strings.TrimSpace(value)
	if title == "" {
		return ""
	}

	letters := strings.TrimFunc(title, func(r rune) bool { return !unicode.IsLetter(r) })
	if letters != "" && !strings.ContainsFunc(letters, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }) {
		title = letters
	}

	first, _ := utf8.DecodeRuneInString(title)
	last, _ := utf8.DecodeLastRuneInString(title)
	return string(first) + "***" + string(last)
}

func distributionCaption(body string) string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		upper := strings.ToUpper(line)
		if line == "" || strings.HasPrefix(upper, "TAG：") || strings.HasPrefix(upper, "TAG:") || strings.HasPrefix(line, "@账号：") || strings.HasPrefix(line, "@账号:") || strings.HasPrefix(line, "话题至少带满 ") {
			continue
		}

		lines = append(lines, line)
	}

	return strings.Join(lines, " ")
}

func distributionExcerpt(body string) string {
	text := []rune(distributionCaption(body))
	if len(text) > 80 {
		return string(text[:80]) + "…"
	}

	return string(text)
}

func (s *Service) groupThumbnails(data []byte) ([]GroupThumbnail, error) {
	var refs []struct {
		ID        string             `json:"id"`
		MediaType enum.FileMediaType `json:"media_type"`
		Bucket    string             `json:"bucket"`
		Key       string             `json:"object_key"`
		VersionID string             `json:"version_id"`
		Storage   enum.FileStorage   `json:"storage"`
	}
	if err := json.Unmarshal(data, &refs); err != nil {
		return nil, err
	}

	var results []GroupThumbnail
	for _, file := range refs {
		entry := GroupThumbnail{
			FileID:    file.ID,
			MediaType: file.MediaType,
		}
		if s.Thumbnails != nil && file.Storage == enum.FileStorageTOS && file.Key != "" {
			ref := objectstore.Reference{
				Bucket:    file.Bucket,
				Key:       file.Key,
				VersionID: file.VersionID,
			}
			url, err := s.Thumbnails.SignThumbnail(ref, file.MediaType, 10*time.Minute)
			if err == nil {
				entry.URL = url
			}
		}

		results = append(results, entry)
	}

	return results, nil
}

// Resolve only a video already selected by the authorized card query.
func (s *Service) loadCardVideo(ctx context.Context, group *DistributionGroup, fileID string) error {
	for i := range group.Thumbnails {
		item := &group.Thumbnails[i]
		if item.FileID != fileID || item.MediaType != enum.FileMP4 {
			continue
		}

		file, err := s.Client.FileObject.Get(ctx, fileID)
		if err != nil {
			return app.WrapMissing(err)
		}

		if file.IdentityPrivate || file.Status != enum.FileReady {
			return app.NotFound()
		}

		if file.Storage != enum.FileStorageTOS || s.VideoPreviews == nil {
			return app.Conflict("视频预览暂不可用")
		}

		uploadedAt := file.CreatedAt
		if file.VerifiedAt != nil {
			uploadedAt = *file.VerifiedAt
		}

		result, err := s.VideoPreviews.VideoPreview(ctx, objectstore.Reference{
			Bucket:    file.Bucket,
			Key:       file.ObjectKey,
			VersionID: file.VersionID,
		}, uploadedAt, 10*time.Minute)
		if err != nil {
			return &app.Error{
				Status:  503,
				Code:    enum.ErrorUnavailable,
				Message: "暂时无法获取视频，请重试",
			}
		}

		item.PreviewState = result.State
		if result.State == enum.PreviewReady {
			item.PlaybackURL = result.URL
		}

		break
	}

	return nil
}
