package okdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	Views     *int `json:"views"`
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
	Key         string
	noteTimeout time.Duration
}

var transport = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
}
var shareURL = regexp.MustCompile(`https://[^\s<>"，。；]+`)
var handle = regexp.MustCompile(`^[\p{L}\p{N}._-]{1,128}$`)
var dyProfile = regexp.MustCompile(`^/user/[a-zA-Z0-9_-]+/?$`)
var xhsProfile = regexp.MustCompile(`^/user/profile/[a-zA-Z0-9_-]+/?$`)
var dyShort = regexp.MustCompile(`^/[a-zA-Z0-9_-]+/?$`)
var xhsShort = regexp.MustCompile(`^/([a-zA-Z]/)?[a-zA-Z0-9_-]+/?$`)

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

	if ValidHandle(raw) {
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

	host := strings.ToLower(u.Host)
	path := u.EscapedPath()
	valid := platform == enum.PlatformDouyin && (host == "v.douyin.com" && dyShort.MatchString(path) || host == "www.douyin.com" && dyProfile.MatchString(path)) ||
		platform == enum.PlatformXiaohongshu && ((host == "xhslink.cn" || host == "xhslink.com") && xhsShort.MatchString(path) || host == "www.xiaohongshu.com" && xhsProfile.MatchString(path))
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
var ErrUncharged = errors.New("平台查询未扣费")

var notFound = errors.New("platform object not found")
var confirmedNotFound = fmt.Errorf("provider confirmed missing object: %w", notFound)

// ErrPostNotFound is returned only when OKData explicitly reports the work is missing.
var ErrPostNotFound = app.Invalid("未查到该作品，请确认链接有效并公开")
var temporaryNoteFailure = fmt.Errorf("temporary note lookup failure: %w", unavailable)

func fetch[T any](ctx context.Context, client Client, path, param, value string) (T, error) {
	return fetchWithKey[T](ctx, client, path, param, value, "")
}

func fetchWithKey[T any](ctx context.Context, client Client, path, param, value, key string) (T, error) {
	var empty T
	if client.Key == "" {
		return empty, &app.Error{
			Status:  http.StatusServiceUnavailable,
			Code:    enum.ErrorUnavailable,
			Message: "OKData 尚未配置",
		}
	}

	query := url.Values{param: {value}}
	// Keep the regular per-request limit while allowing settlement note checks
	// to spend their remaining overall budget on a slow provider response.
	ctx, cancel := context.WithTimeout(ctx, max(20*time.Second, client.noteTimeout))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.okdata.online/v1/"+path+"?"+query.Encode(), nil)
	if err != nil {
		return empty, unavailable
	}

	req.Header.Set("Authorization", "Bearer "+client.Key)
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}

	response, err := transport.Do(req)
	if err != nil {
		return empty, unavailable
	}

	defer response.Body.Close()
	var envelope struct {
		Code              string          `json:"code"`
		Data              T               `json:"data"`
		Charged           *bool           `json:"charged"`
		Retry             json.RawMessage `json:"retry"`
		RetryAfterSeconds int             `json:"retry_after_seconds"`
	}

	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&envelope); err != nil {
		return empty, unavailable
	}

	if strings.HasPrefix(key, "stats-") && envelope.Charged != nil && !*envelope.Charged && (response.StatusCode != 200 || envelope.Code != "ok") {
		return empty, ErrUncharged
	}

	if envelope.Code == "not_found" && (response.StatusCode == http.StatusOK || response.StatusCode == http.StatusNotFound) {
		return empty, confirmedNotFound
	}

	if response.StatusCode == 404 || envelope.Code == "not_found" || envelope.Code == "invalid_params" {
		return empty, notFound
	}

	if response.StatusCode != 200 || envelope.Code != "ok" {
		if path == "xiaohongshu/notes/get" && response.StatusCode >= 500 &&
			(envelope.Code == "fetch_failed" || envelope.Code == "upstream_failed" || envelope.Code == "upstream_busy" || envelope.Code == "timeout") &&
			string(envelope.Retry) != `"no"` && envelope.RetryAfterSeconds == 0 && response.Header.Get("Retry-After") == "" {
			return empty, temporaryNoteFailure
		}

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
	var candidates []Account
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

		if platform == enum.PlatformDouyin {
			candidates = result.Items
			if strings.Trim(value, "0123456789") != "" {
				return client.douyinProfileByHandle(ctx, value, candidates)
			}
		}
	}

	account, err := client.accountProfile(ctx, platform, param, value)
	if err != nil && !errors.Is(err, notFound) {
		return Account{}, err
	}

	if account.ID == "" || param == "id" && account.ID != value && !strings.EqualFold(account.Username, value) {
		if len(candidates) > 0 {
			return client.douyinProfileByHandle(ctx, value, candidates)
		}

		return Account{}, app.Invalid("未找到该账号，请核对账号后再试")
	}

	return account, nil
}

func (client Client) accountProfile(ctx context.Context, platform enum.Platform, param, value string) (Account, error) {
	result, err := fetch[struct {
		Item Account `json:"item"`
	}](ctx, client, platformName(platform)+"/users/get", param, value)
	return result.Item, err
}

func (client Client) douyinProfileByHandle(ctx context.Context, handle string, candidates []Account) (Account, error) {
	// Search can omit the public handle. Bound paid profile lookups per input.
	const maxProfiles = 5
	checked := make(map[string]bool)
	incomplete := false
	for _, candidate := range candidates {
		if candidate.ID == "" || candidate.Username != "" || checked[candidate.ID] {
			continue
		}

		if len(checked) == maxProfiles {
			incomplete = true
			break
		}

		checked[candidate.ID] = true
		profile, err := client.accountProfile(ctx, enum.PlatformDouyin, "id", candidate.ID)
		if errors.Is(err, notFound) {
			continue
		}

		if err != nil {
			return Account{}, err
		}

		if profile.ID != candidate.ID || profile.Username == "" {
			incomplete = true
			continue
		}

		if strings.EqualFold(profile.Username, handle) {
			return profile, nil
		}
	}

	if incomplete {
		return Account{}, unavailable
	}

	return Account{}, app.Invalid("未找到该账号，请核对账号后再试")
}

func (client Client) Post(ctx context.Context, platform enum.Platform, link string) (Post, error) {
	post, err := client.findPost(ctx, platform, link)
	if err == nil && post.Author.ID == "" {
		return Post{}, unavailable
	}

	return post, err
}

// FindPost verifies the work itself, including when author details are omitted.
func (client Client) FindPost(ctx context.Context, platform enum.Platform, link string) (Post, error) {
	if platform == enum.PlatformXiaohongshu {
		client.noteTimeout = 45 * time.Second
	}

	return client.findPost(ctx, platform, link)
}

func (client Client) findPost(ctx context.Context, platform enum.Platform, link string) (Post, error) {
	switch platform {
	case enum.PlatformXiaohongshu:
		return client.note(ctx, link)
	case enum.PlatformDouyin:
		return client.lookupPost(ctx, "douyin/videos/get", "url", link, "", "")
	default:
		return Post{}, app.Invalid("请选择发布平台")
	}
}

func (client Client) lookupPost(ctx context.Context, path, param, value, key, expectedID string) (Post, error) {
	result, err := fetchWithKey[struct {
		Item Post `json:"item"`
	}](ctx, client, path, param, value, key)
	if errors.Is(err, confirmedNotFound) {
		return Post{}, ErrPostNotFound
	}

	if errors.Is(err, notFound) {
		return Post{}, app.Invalid("未查到该作品，请确认链接有效并公开")
	}

	if err != nil {
		return Post{}, err
	}

	if result.Item.ID == "" || (expectedID != "" && result.Item.ID != expectedID) {
		return Post{}, unavailable
	}

	return result.Item, nil
}

// PublicationMetrics makes exactly one provider call per scheduled metric job.
func (client Client) PublicationMetrics(ctx context.Context, platform enum.Platform, link, key string, views bool) (Metrics, error) {
	switch platform {
	case enum.PlatformXiaohongshu:
		const path = "xiaohongshu/notes/get"
		if client.Key != "" {
			id, _, err := noteLookup(ctx, link)
			if err != nil {
				return Metrics{}, err
			}

			if id != "" {
				post, err := client.lookupPost(ctx, path, "id", id, key+"-note-"+id, id)
				return post.Metrics, err
			}
		}

		post, err := client.lookupPost(ctx, path, "url", link, key, "")
		return post.Metrics, err
	case enum.PlatformDouyin:
		path := "douyin/videos/get"
		if views {
			path = "douyin/videos/metrics"
		}

		post, err := client.lookupPost(ctx, path, "url", link, key, "")
		return post.Metrics, err
	default:
		return Metrics{}, app.Invalid("请选择发布平台")
	}
}
