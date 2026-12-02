package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/clary-work01/pointflow-api/internal/infra/db"
	"github.com/clary-work01/pointflow-api/internal/platform/config"
	"github.com/clary-work01/pointflow-api/internal/platform/logx"
	"github.com/clary-work01/pointflow-api/internal/reconcile"
)

func main() {
	code, err := run()
	if err != nil {
		slog.Error("reconcile failed", "error", err) // 只在這裡 log 一次
	}
	os.Exit(code)
}

// 回傳 exit code：
// 0 = 帳都對
// 1 = 程式出錯
// 2 = 帳對不上
func run() (int, error) {
	cfg, err := config.Load()
	if err != nil {
		return 1, fmt.Errorf("load config: %w", err)
	}

	slog.SetDefault(logx.New(cfg.IsProduction()))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	gormDB, err := db.NewMySQL(ctx, cfg.DatabaseURL)
	if err != nil {
		return 1, fmt.Errorf("connect mysql: %w", err)
	}

	svc := reconcile.NewService(gormDB, reconcile.NewRepo())
	misMatches, err := svc.Run(ctx)
	if err != nil {
		return 1, fmt.Errorf("run reconcile: %w", err)
	}

	// 對不上不是程式錯誤，用 WARN
	for _, f := range misMatches {
		slog.Warn("reconcile mismatch",
			"check", f.Check,
			"ref", f.Ref,
			"detail", f.Detail)
	}
	slog.Info("reconcile finished", "mismatches", len(misMatches))

	if len(misMatches) > 0 {
		return 2, nil
	}
	return 0, nil
}
