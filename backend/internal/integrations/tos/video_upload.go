package tos

import (
	"context"
	"mime"
	"time"

	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
	sdk "github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	sdkenum "github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

// Completing an upload emits the event consumed by the TOS workflow. The
// verified file fits in a single server-side part (the app limit is 500 MiB).
func (gateway *Gateway) completeVideoUpload(ctx context.Context, request objectstore.CopyRequest) (objectstore.Metadata, error) {
	target := request.Destination
	upload, err := gateway.client.CreateMultipartUploadV2(ctx, &sdk.CreateMultipartUploadV2Input{
		Bucket:             target.Bucket,
		Key:                target.Key,
		ACL:                sdkenum.ACLPrivate,
		ContentType:        string(request.MediaType),
		ContentDisposition: mime.FormatMediaType("attachment", map[string]string{"filename": request.FileName}),
		CacheControl:       "private, no-store",
	})
	if err != nil {
		return objectstore.Metadata{}, err
	}

	completed := false
	defer func() {
		if completed {
			return
		}

		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, abortErr := gateway.client.AbortMultipartUpload(cleanup, &sdk.AbortMultipartUploadInput{
			Bucket:   target.Bucket,
			Key:      target.Key,
			UploadID: upload.UploadID,
		})
		if abortErr != nil && sdk.StatusCode(abortErr) != 404 {
			logging.Warn(cleanup).Int("status", sdk.StatusCode(abortErr)).Msg("清理未完成的视频分片上传失败")
		}
	}()

	part, err := gateway.client.UploadPartCopyV2(ctx, &sdk.UploadPartCopyV2Input{
		Bucket:            target.Bucket,
		Key:               target.Key,
		UploadID:          upload.UploadID,
		PartNumber:        1,
		SrcBucket:         request.Source.Bucket,
		SrcKey:            request.Source.Key,
		SrcVersionID:      request.Source.VersionID,
		CopySourceIfMatch: request.SourceETag,
	})
	if err != nil {
		return objectstore.Metadata{}, err
	}

	result, err := gateway.client.CompleteMultipartUploadV2(ctx, &sdk.CompleteMultipartUploadV2Input{
		Bucket:          target.Bucket,
		Key:             target.Key,
		UploadID:        upload.UploadID,
		ForbidOverwrite: true,
		Parts: []sdk.UploadedPartV2{{
			PartNumber: part.PartNumber,
			ETag:       part.ETag,
		}},
	})
	if err != nil {
		return objectstore.Metadata{}, err
	}

	completed = true
	return objectstore.Metadata{
		ETag:      result.ETag,
		VersionID: result.VersionID,
	}, nil
}
