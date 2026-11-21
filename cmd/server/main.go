package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/clary-work01/pointflow-api/internal/api"
	"github.com/clary-work01/pointflow-api/internal/infra/db"
	"github.com/clary-work01/pointflow-api/internal/platform/config"
	"github.com/clary-work01/pointflow-api/internal/platform/logx"
)

const (
	startupTimeout  = 5 * time.Second
	shutdownTimeout = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// ---- 監聽關機訊號 ----
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ---- Config ----
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.Info("load config success")

	// ---- Logger ----
	logger := logx.New(cfg.IsProduction())
	slog.SetDefault(logger)

	// ---- MySQL ----
	startCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	gormDB, err := db.NewMySQL(startCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect mysql: %w", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}
	slog.Info("connect mysql success")

	defer func() {
		sqlDB.Close()
		slog.Info("mysql closed")
	}()

	// ---- Routes  ----
	r := api.NewRouter(logger)

	// ---- Start Server ----
	server := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,

		ReadHeaderTimeout: 5 * time.Second,  // 讀完 request header 的上限
		ReadTimeout:       10 * time.Second, // 讀完整個 request（header + body）的上限
		WriteTimeout:      15 * time.Second, // 從讀完 header 到寫完 response 的上限
		IdleTimeout:       60 * time.Second, // keep-alive 連線閒置多久後關掉
		MaxHeaderBytes:    1 << 20,          // header 最大 1MB（這是預設值，寫出來比較清楚）
	}
	// 在 goroutine 裡啟動 server
	errCh := make(chan error, 1)
	go func() {
		slog.Info("server starting", "port", cfg.Port)
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// 等待：訊號 or 啟動失敗
	select {
	case err := <-errCh:
		return fmt.Errorf("listen and serve: %w", err)
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	}

	// 恢復預設行為：再按一次 Ctrl+C 會直接強制結束
	stop()

	// 優雅關閉
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	slog.Info("server stopped gracefully")

	return nil
}
