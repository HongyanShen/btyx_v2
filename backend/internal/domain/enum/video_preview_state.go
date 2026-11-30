package enum

type VideoPreviewState string

const (
	PreviewRunning VideoPreviewState = "running"
	PreviewReady   VideoPreviewState = "ready"
	PreviewFailed  VideoPreviewState = "failed"
	PreviewDelayed VideoPreviewState = "delayed"
)
