package logx

import (
	"log/slog"
	"os"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
)

func New(isProd bool) *slog.Logger {
	var h slog.Handler

	if isProd {
		h = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	} else {
		// h = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
		h = tint.NewTextHandler(os.Stdout, &tint.Options{
			Level:      slog.LevelDebug,
			TimeFormat: "15:04:05.000",
			// 輸出不是 terminal（例如 > app.log 或 | grep）時關掉顏色，
			// 否則檔案裡會塞滿 \x1b[32m 這種 ANSI 控制碼
			NoColor: !isatty.IsTerminal(os.Stdout.Fd()),
		})
	}

	return slog.New(h)
}
