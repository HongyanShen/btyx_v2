package okdatafixture

import (
	"context"
	"fmt"
	"sync"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/accounts"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
)

// Reader contains only works registered by the current test.
type Reader struct {
	authors     sync.Map
	PublishedAt *time.Time
}

func (r *Reader) Account(_ context.Context, platform enum.Platform, handle string) (okdata.Account, error) {
	return okdata.Account{
		ID:       string(platform) + "-" + handle,
		Username: handle,
		Name:     "测试账号",
	}, nil
}

func (r *Reader) Post(_ context.Context, platform enum.Platform, link string) (okdata.Post, error) {
	value, ok := r.authors.Load(string(platform) + " " + link)
	if !ok {
		return okdata.Post{}, fmt.Errorf("unregistered fixture work")
	}

	return okdata.Post{
		Author:      value.(okdata.Account),
		PublishedAt: r.PublishedAt,
	}, nil
}

func BindPlatforms(ctx context.Context, service *accounts.Service, uid string, platforms ...enum.Platform) error {
	for _, platform := range platforms {
		if err := service.Bind(ctx, "fixture-operator", uid, accounts.BindInput{
			Platform: platform,
			Value:    uid,
		}); err != nil {
			return err
		}
	}

	return nil
}

func Register(ctx context.Context, service *accounts.Service, uid string, platform enum.Platform, link string) error {
	reader := service.Reader.(*Reader)
	input := accounts.BindInput{
		Platform: platform,
		Value:    uid,
	}
	if err := service.Bind(ctx, "fixture-operator", uid, input); err != nil {
		return err
	}

	author, err := reader.Account(ctx, platform, uid)
	if err != nil {
		return err
	}

	reader.authors.Store(string(platform)+" "+link, author)
	return nil
}

func Submit(ctx context.Context, service *submission.Service, uid, id string, input submission.SubmitInput) error {
	if err := Register(ctx, service.Accounts, uid, input.Platform, input.URL); err != nil {
		return err
	}

	return service.Submit(ctx, uid, id, input)
}
