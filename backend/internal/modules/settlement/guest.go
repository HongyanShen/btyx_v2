package settlement

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"context"
	"golang.org/x/net/html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GuestVisibility opens a public share link without cookies or platform credentials.
func GuestVisibility(ctx context.Context, platform enum.Platform, raw string) enum.Visibility {
	if _, err := submission.WorkKey(platform, raw); err != nil {
		return enum.VisibilityUnknown
	}

	client := http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 || !guestHost(platform, req.URL) {
				return http.ErrUseLastResponse
			}

			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return enum.VisibilityUnknown
	}

	resp, err := client.Do(req)
	if err != nil {
		return enum.VisibilityUnknown
	}

	defer resp.Body.Close()
	if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
		return enum.VisibilityUnavailable
	}

	if resp.StatusCode != http.StatusOK {
		return enum.VisibilityUnknown
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return enum.VisibilityUnknown
	}

	return guestPageVisibility(string(data))
}

func guestHost(platform enum.Platform, u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}

	host := strings.ToLower(u.Hostname())
	if platform == enum.PlatformDouyin {
		return host == "douyin.com" || strings.HasSuffix(host, ".douyin.com") || host == "www.iesdouyin.com"
	}

	return host == "xhslink.cn" || host == "xhslink.com" || host == "xiaohongshu.com" || strings.HasSuffix(host, ".xiaohongshu.com")
}

func guestPageVisibility(body string) enum.Visibility {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return enum.VisibilityUnknown
	}

	var media, workData, removed, challenge bool
	for element := range doc.Descendants() {
		if element.Type != html.ElementNode {
			continue
		}

		switch element.Data {
		case "script":
			if element.FirstChild != nil {
				data := element.FirstChild.Data
				workData = workData || strings.Contains(data, `"awemeId"`) || strings.Contains(data, `"noteId"`) || strings.Contains(data, `"aweme_id"`)
			}
		case "meta":
			var key, value string
			for _, attr := range element.Attr {
				if attr.Key == "property" || attr.Key == "name" {
					key = attr.Val
				}

				if attr.Key == "content" {
					value = attr.Val
				}
			}
			media = media || (key == "og:video" || key == "og:image") && value != ""
		case "title", "h1", "h2", "p", "div":
			if element.FirstChild == nil || element.FirstChild != element.LastChild || element.FirstChild.Type != html.TextNode {
				continue
			}
			label := strings.TrimSpace(element.FirstChild.Data)
			if element.Data == "title" {
				challenge = challenge || strings.Contains(label, "安全验证") || strings.Contains(label, "登录") || strings.Contains(label, "验证码")
			}
			switch label {
			case "笔记已被删除", "该笔记已删除", "作品已被删除", "作品已下架", "该作品已设为私密", "当前笔记暂时无法浏览":
				removed = true
			}
		}
	}

	if challenge {
		return enum.VisibilityUnknown
	}

	if media && workData {
		return enum.VisibilityVisible
	}

	if removed {
		return enum.VisibilityUnavailable
	}

	return enum.VisibilityUnknown
}
