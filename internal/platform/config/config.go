package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv      string
	Port        string
	DatabaseURL string
}

func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

// 所有環境變數只在 config 讀一次，其他地方只拿 cfg，也只在這裡集中驗證
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		// production 沒有 .env 是正常的，不用印；但檔案存在卻讀不了（權限、格式錯誤）就要回報
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	cfg := Config{
		AppEnv:      getEnv("APP_ENV", "dev"),
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: getEnv("DATABASE_URL", ""),
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) validate() error {
	var errs []error

	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	switch c.AppEnv {
	case "dev", "production":
	default:
		// %q: 把字串加上雙引號輸出
		errs = append(errs, fmt.Errorf("APP_ENV must be dev or production, got %q", c.AppEnv))
	}

	// 一次回報所有錯，不用改一個重啟一次
	return errors.Join(errs...)
}

func getEnv(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}
