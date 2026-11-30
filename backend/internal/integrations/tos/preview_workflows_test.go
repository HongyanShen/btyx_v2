package tos

import (
	"encoding/json"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/objectstore"
)

func TestVideoPreviewUsesLatestTranscodeAndWaitsForReadableOutput(t *testing.T) {
	var list workflowList
	err := json.Unmarshal([]byte(`{"Items":[
		{"Object":"a","State":"Success","Tasks":[{"Type":"Screenshot"}]},
		{"Object":"a","State":"Running","Tasks":[{"Type":"Transcode"}]},
		{"Object":"a","State":"Failed","Tasks":[{"Type":"VideoTranscode"}]},
		{"Object":"b","State":"Cancel","Tasks":[{"Type":"VideoTranscode"}]},
		{"Object":"c","State":"Success","Tasks":[{"Type":"VideoTranscode"}]}
	]}`), &list)
	if err != nil {
		t.Fatal(err)
	}

	workflows := &previewWorkflows{
		bucket:  "test",
		records: list.previewStates(),
		expires: time.Now().Add(time.Hour),
	}
	old := time.Now().Add(-time.Hour)
	for _, check := range []struct {
		key      string
		uploaded time.Time
		want     enum.VideoPreviewState
	}{
		{"a", old, enum.PreviewRunning},
		{"b", old, enum.PreviewFailed},
		{"c", old, enum.PreviewDelayed},
		{"missing", old, enum.PreviewDelayed},
		{"new", time.Now(), enum.PreviewRunning},
	} {
		ref := objectstore.Reference{
			Bucket: "test",
			Key:    check.key,
		}
		if got := workflows.status(t.Context(), ref, check.uploaded); got != check.want {
			t.Errorf("preview %s: got %s, want %s", check.key, got, check.want)
		}
	}
}
