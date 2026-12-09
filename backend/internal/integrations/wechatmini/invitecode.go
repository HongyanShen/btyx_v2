package wechatmini

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

// InviteCode returns the mini-program code for the page that captures first-launch attribution.
func (c *PhoneClient) InviteCode(ctx context.Context, scene, version string) ([]byte, error) {
	if version != "release" && version != "trial" && version != "develop" {
		version = "release"
	}

	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, unavailable("微信小程序码暂时不可用")
	}

	payload, err := json.Marshal(struct {
		Scene   string `json:"scene"`
		Page    string `json:"page"`
		Version string `json:"env_version"`
		Check   bool   `json:"check_path"`
	}{scene, "pages/home/index", version, version == "release"})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/wxa/getwxacodeunlimit?access_token="+url.QueryEscape(token), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return nil, unavailable("邀请海报生成失败")
	}

	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil || res.StatusCode != 200 || len(body) >= 2<<20 {
		return nil, unavailable("邀请海报生成失败")
	}

	kind := http.DetectContentType(body)
	if kind != "image/jpeg" && kind != "image/png" {
		return nil, unavailable("微信暂未生成小程序码，请稍后重试")
	}

	return body, nil
}
