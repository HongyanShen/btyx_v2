package main

import (
	"context"
	"os"

	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/platform/database"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"baituber.cn/yanxuan/v2/internal/platform/telemetry"
)

func main() {
	ctx := logging.WithLogger(context.Background(), logging.New(os.Stderr, "migrate"))
	cfg, err := config.Load(config.Path())
	if err != nil {
		logging.Error(ctx, err).Msg("读取迁移配置失败")
		os.Exit(1)
	}

	ctx, closeLogs, err := telemetry.Open(ctx, cfg, "migrate")
	if err != nil {
		logging.Error(ctx, err).Msg("初始化日志和链路追踪失败")
		os.Exit(1)
	}

	defer closeLogs()

	if err := database.Migrate(ctx, cfg); err != nil {
		logging.Error(ctx, err).Msg("Ent migration failed")
		closeLogs()
		os.Exit(1)
	}

	logging.Info(ctx).Str("schema", cfg.Schema).Msg("Ent migration completed")
}
