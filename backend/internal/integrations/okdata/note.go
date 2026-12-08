package okdata

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/internal/platform/app"
	"github.com/segmentio/ksuid"
)

var notePath = regexp.MustCompile(`^/(?:discovery/item|explore)/([0-9a-fA-F]{24})/?$`)

func (client Client) note(ctx context.Context, link string) (Post, error) {
	const path = "xiaohongshu/notes/get"
	if client.Key == "" {
		return client.lookupPost(ctx, path, "url", link, "", "")
	}

	timeout := client.noteTimeout
	if timeout == 0 {
		// Leave time for the submission transaction within the miniapp request.
		timeout = 17 * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	noteID, pageURL, err := noteLookup(ctx, link)
	if err != nil {
		return Post{}, err
	}

	key := ksuid.New().String()
	if noteID == "" {
		return client.lookupPost(ctx, path, "url", pageURL, key, "")
	}

	post, err := client.lookupPost(ctx, path, "id", noteID, key, noteID)
	if !errors.Is(err, temporaryNoteFailure) {
		return post, err
	}

	select {
	case <-ctx.Done():
		return Post{}, unavailable
	case <-time.After(300 * time.Millisecond):
	}

	post, err = client.lookupPost(ctx, path, "id", noteID, key, noteID)
	if !errors.Is(err, temporaryNoteFailure) || ctx.Err() != nil {
		return post, err
	}

	return client.lookupPost(ctx, path, "url", pageURL, ksuid.New().String(), noteID)
}

// Resolve only the public short link. The note page's query can contain access tokens.
func noteLookup(ctx context.Context, link string) (string, string, error) {
	source, err := url.Parse(link)
	if err != nil || source.Scheme != "https" || source.User != nil {
		return "", "", app.Invalid("请提供小红书 HTTPS 作品链接")
	}

	switch strings.ToLower(source.Host) {
	case "www.xiaohongshu.com":
		return "", link, nil
	case "xhslink.cn", "xhslink.com":
	default:
		return "", "", app.Invalid("请提供小红书作品分享链接")
	}

	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(resolveCtx, http.MethodGet, source.String(), nil)
	if err != nil {
		return "", "", unavailable
	}

	response, err := transport.Do(req)
	if err != nil {
		return "", "", unavailable
	}

	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	case http.StatusNotFound, http.StatusGone:
		return "", "", app.Invalid("未查到该作品，请确认链接有效并公开")
	default:
		return "", "", unavailable
	}

	target, err := response.Location()
	if err != nil || target.Scheme != "https" || target.User != nil || !strings.EqualFold(target.Host, "www.xiaohongshu.com") {
		return "", "", unavailable
	}

	match := notePath.FindStringSubmatch(target.EscapedPath())
	if match == nil {
		return "", "", unavailable
	}

	target.RawQuery = ""
	target.ForceQuery = false
	target.Fragment = ""
	return strings.ToLower(match[1]), target.String(), nil
}
