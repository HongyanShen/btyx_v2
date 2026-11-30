package main

import (
	"context"
	"os"

	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"baituber.cn/yanxuan/v2/internal/platform/telemetry"
)

func main() {
	ctx := logging.WithLogger(context.Background(), logging.New(os.Stderr, "miniapi"))
	cfg, err := config.Load(config.Path())
	if err != nil {
		logging.Error(ctx, err).Msg("读取配置失败")
		os.Exit(1)
	}

	ctx, closeLogs, err := telemetry.Open(ctx, cfg, "miniapi")
	if err != nil {
		logging.Error(ctx, err).Msg("初始化日志和链路追踪失败")
		os.Exit(1)
	}

	defer closeLogs()
	if err := serve(ctx, cfg); err != nil {
		logging.Error(ctx, err).Msg("小程序 API 启动失败")
		closeLogs()
		os.Exit(1)
	}
}
