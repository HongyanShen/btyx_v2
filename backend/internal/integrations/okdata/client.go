package okdata

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/platform/app"
)

type Account struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

type Metrics struct {
	Likes     *int `json:"likes"`
	Comments  *int `json:"comments"`
	Favorites *int `json:"favorites"`
}

type Post struct {
	ID          string     `json:"id"`
	Author      Account    `json:"author"`
	Metrics     Metrics    `json:"metrics"`
	PublishedAt *time.Time `json:"published_at"`
}

type Reader interface {
	Account(context.Context, enum.Platform, string) (Account, error)
	Post(context.Context, enum.Platform, string) (Post, error)
}

type Client struct {
	Key string
}

var transport = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
}
var shareURL = regexp.MustCompile(`https://[^\s<>"，。；]+`)
var handle = regexp.MustCompile(`^[\p{L}\p{N}._-]{1,128}$`)

func platformName(platform enum.Platform) string {
	switch platform {
	case enum.PlatformDouyin:
		return "douyin"
	case enum.PlatformXiaohongshu:
		return "xiaohongshu"
	}

	return ""
}

func accountInput(platform enum.Platform, raw string) (string, string, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, `https\://`, "https://"))
	invalid := app.Invalid("请填写对应平台的账号 ID、主页链接或主页分享文案")
	if !platform.Valid() || len(raw) > 4096 {
		return "", "", invalid
	}

	if handle.MatchString(raw) {
		return "id", raw, nil
	}

	links := shareURL.FindAllString(raw, -1)
	if len(links) != 1 {
		return "", "", invalid
	}

	u, err := url.Parse(links[0])
	if err != nil || u.User != nil || u.Port() != "" || len(strings.Trim(u.Path, "/")) == 0 {
		return "", "", invalid
	}

	host := strings.ToLower(u.Hostname())
	valid := platform == enum.PlatformDouyin && (host == "v.douyin.com" || host == "www.douyin.com" && strings.HasPrefix(u.Path, "/user/")) ||
		platform == enum.PlatformXiaohongshu && (host == "xhslink.cn" || host == "xhslink.com" || host == "www.xiaohongshu.com" && strings.HasPrefix(u.Path, "/user/profile/"))
	if !valid {
		return "", "", invalid
	}

	return "url", u.String(), nil
}

var unavailable = &app.Error{
	Status:  http.StatusServiceUnavailable,
	Code:    enum.ErrorUnavailable,
	Message: "平台数据暂时无法核实，请稍后重试",
}
var notFound = errors.New("platform object not found")

func fetch[T any](ctx context.Context, client Client, path, param, value string) (T, error) {
	var empty T
	if client.Key == "" {
		return empty, &app.Error{
			Status:  http.StatusServiceUnavailable,
			Code:    enum.ErrorUnavailable,
			Message: "OKData 尚未配置",
		}
	}

	query := url.Values{param: {value}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.okdata.online/v1/"+path+"?"+query.Encode(), nil)
	if err != nil {
		return empty, unavailable
	}

	req.Header.Set("Authorization", "Bearer "+client.Key)
	response, err := transport.Do(req)
	if err != nil {
		return empty, unavailable
	}

	defer response.Body.Close()
	var envelope struct {
		Code string `json:"code"`
		Data T      `json:"data"`
	}

	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&envelope); err != nil {
		return empty, unavailable
	}

	if response.StatusCode == 404 || envelope.Code == "not_found" || envelope.Code == "invalid_params" {
		return empty, notFound
	}

	if response.StatusCode != 200 || envelope.Code != "ok" {
		return empty, unavailable
	}

	return envelope.Data, nil
}

func (client Client) Account(ctx context.Context, platform enum.Platform, value string) (Account, error) {
	param, value, err := accountInput(platform, value)
	if err != nil {
		return Account{}, err
	}

	path := platformName(platform) + "/users/"
	// Public account handles and internal platform IDs are distinct.
	if param == "id" && !strings.HasPrefix(value, "MS4") && !(platform == enum.PlatformXiaohongshu && len(value) == 24) {
		result, err := fetch[struct {
			Items []Account `json:"items"`
		}](ctx, client, path+"search", "query", value)
		if err != nil && !errors.Is(err, notFound) {
			return Account{}, err
		}

		var match Account
		for _, candidate := range result.Items {
			if candidate.ID != "" && (candidate.ID == value || strings.EqualFold(candidate.Username, value)) {
				if match.ID != "" && match.ID != candidate.ID {
					return Account{}, app.Invalid("账号结果不唯一，请粘贴个人主页链接")
				}

				match = candidate
			}
		}

		if match.ID != "" {
			return match, nil
		}
	}

	result, err := fetch[struct {
		Item Account `json:"item"`
	}](ctx, client, path+"get", param, value)
	if err != nil && !errors.Is(err, notFound) {
		return Account{}, err
	}

	if result.Item.ID == "" || param == "id" && result.Item.ID != value && !strings.EqualFold(result.Item.Username, value) {
		return Account{}, app.Invalid("找不到该账号，请检查号码或粘贴个人主页链接")
	}

	return result.Item, nil
}

func (client Client) Post(ctx context.Context, platform enum.Platform, link string) (Post, error) {
	path := "douyin/videos/get"
	if platform == enum.PlatformXiaohongshu {
		path = "xiaohongshu/notes/get"
	} else if platform != enum.PlatformDouyin {
		return Post{}, app.Invalid("请选择发布平台")
	}

	result, err := fetch[struct {
		Item Post `json:"item"`
	}](ctx, client, path, "url", link)
	if errors.Is(err, notFound) {
		return Post{}, app.Invalid("未查到该作品，请确认链接有效并公开")
	}

	if err != nil {
		return Post{}, err
	}

	if result.Item.Author.ID == "" || result.Item.ID == "" {
		return Post{}, unavailable
	}

	return result.Item, nil
}
