package wechatmini

import (
	"context"
	"errors"
	"net/url"

	"baituber.cn/yanxuan/v2/internal/platform/wxnotice"
)

type CardSender struct {
	wechat *PhoneClient
	state  string
}

func NewCardSender(appID, appSecret, state string) *CardSender {
	return &CardSender{
		wechat: NewPhoneClient(appID, appSecret),
		state:  state,
	}
}

func (c *CardSender) SendCard(ctx context.Context, openid string, card wxnotice.Card) (int, error) {
	token, err := c.wechat.accessToken(ctx)
	if err != nil {
		return 0, wxnotice.ErrBeforeSend
	}

	var result struct {
		Code *int `json:"errcode"`
	}
	payload := struct {
		To    string `json:"touser"`
		State string `json:"miniprogram_state"`
		wxnotice.Card
	}{
		To:    openid,
		State: c.state,
		Card:  card,
	}
	if err = c.wechat.post(ctx, "/cgi-bin/message/subscribe/send?access_token="+url.QueryEscape(token), payload, &result); err != nil || result.Code == nil {
		return 0, errors.New("未收到微信订阅消息回执")
	}

	return *result.Code, nil
}
