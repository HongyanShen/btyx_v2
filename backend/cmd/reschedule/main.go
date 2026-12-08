package main

import (
	"context"
	"flag"
	"os"

	"baituber.cn/yanxuan/v2/internal/business"
	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
)

func main() {
	ctx := logging.WithLogger(context.Background(), logging.New(os.Stderr, "reschedule"))
	if err := run(ctx); err != nil {
		logging.Error(ctx, err).Msg("重排未入账记录失败")
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dailyClock := flag.String("daily-clock", "", "同时调整现有日结配置的北京时间（HH:mm）")
	flag.Parse()
	cfg, err := config.Load(config.Path())
	if err != nil {
		return err
	}

	service, err := business.New(ctx, cfg)
	if err != nil {
		return err
	}

	defer service.Close()
	count, err := service.ReschedulePending(ctx, *dailyClock)
	if err != nil {
		return err
	}

	logging.Info(ctx).Int("changed", count).Msg("已按当前配置核对未入账记录")
	return nil
}
