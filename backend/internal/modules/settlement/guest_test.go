package settlement

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"testing"
)

func TestGuestPageUsesPublicPostEvidence(t *testing.T) {
	const post = `<meta content="thumbnail" property="og:image"><script>{"noteId":"note"}</script>`
	for _, sample := range []struct {
		html string
		want enum.Visibility
	}{
		{post, enum.VisibilityVisible},
		{"<title>安全验证</title>" + post, enum.VisibilityUnknown},
		{"<h1>作品已下架</h1>", enum.VisibilityUnavailable},
		{"<script>const msg='作品已下架'</script>", enum.VisibilityUnknown},
		{"<title>小红书</title>", enum.VisibilityUnknown},
	} {
		if got := guestPageVisibility(sample.html); got != sample.want {
			t.Errorf("got %s, want %s", got, sample.want)
		}
	}
}
