package tos

import (
	"context"
	"errors"
	"net/http"
	"path"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
	sdk "github.com/volcengine/ve-tos-golang-sdk/v2/tos"
)

// The upload workflow writes previews beside the immutable objects directory.
func (gateway *Gateway) VideoPreview(ctx context.Context, source objectstore.Reference, uploadedAt time.Time, lifetime time.Duration) (objectstore.VideoPreview, error) {
	dir := path.Dir(source.Key)
	if path.Base(dir) != "objects" || path.Ext(source.Key) != ".mp4" {
		return objectstore.VideoPreview{State: enum.PreviewDelayed}, nil
	}

	output := objectstore.Reference{
		Bucket: source.Bucket,
		Key:    path.Join(path.Dir(dir), "previews", path.Base(source.Key)),
	}
	metadata, err := gateway.Inspect(ctx, output)
	if err != nil {
		if sdk.StatusCode(err) != http.StatusNotFound {
			return objectstore.VideoPreview{}, err
		}

		state := gateway.workflows.status(ctx, source, uploadedAt)
		return objectstore.VideoPreview{State: state}, nil
	}

	if metadata.Size <= 0 {
		return objectstore.VideoPreview{}, errors.New("empty video preview")
	}

	output.VersionID = metadata.VersionID
	videoURL, err := gateway.signRead(output, lifetime, map[string]string{
		"response-content-type":        "video/mp4",
		"response-content-disposition": "inline",
	})
	if err != nil {
		return objectstore.VideoPreview{}, err
	}

	posterURL, err := gateway.signRead(output, lifetime, map[string]string{
		"x-tos-process": "video/snapshot,t_0,f_jpg,m_fast",
	})
	if err != nil {
		return objectstore.VideoPreview{}, err
	}

	return objectstore.VideoPreview{
		State:     enum.PreviewReady,
		URL:       videoURL,
		PosterURL: posterURL,
	}, nil
}
