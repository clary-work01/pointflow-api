package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv      string
	Port        string
	DatabaseURL string

	PaymentEncKey     []byte // PAYMENT_ENC_KEY，base64 的 32 bytes：openssl rand -base64 32
	PaymentKeyVersion int    // PAYMENT_KEY_VERSION，預設 1
	CallbackBaseURL   string // CALLBACK_BASE_URL，支付商連得到的公網網址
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

	var errs []error // 一次回報所有錯，不用改一個重啟一次

	cfg := Config{
		AppEnv:            envString("APP_ENV", "dev"),
		Port:              envString("PORT", "8080"),
		DatabaseURL:       envString("DATABASE_URL", ""),
		PaymentEncKey:     envBase64("PAYMENT_ENC_KEY", &errs),
		PaymentKeyVersion: envInt("PAYMENT_KEY_VERSION", 1, &errs),
		CallbackBaseURL:   envString("CALLBACK_BASE_URL", ""),
	}

	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.CallbackBaseURL == "" {
		errs = append(errs, errors.New("CALLBACK_BASE_URL is required"))
	}
	if len(cfg.PaymentEncKey) != 32 {
		errs = append(errs, fmt.Errorf("PAYMENT_ENC_KEY must decode to 32 bytes, got %d", len(cfg.PaymentEncKey)))
	}
	if cfg.AppEnv != "dev" && cfg.AppEnv != "production" {
		errs = append(errs, fmt.Errorf("APP_ENV must be dev or production, got %q", cfg.AppEnv))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func envString(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func envInt(key string, def int, errs *[]error) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s must be int: %w", key, err))
	}
	return n
}

func envBase64(key string, errs *[]error) []byte {
	b, err := base64.StdEncoding.DecodeString(os.Getenv(key))
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s must be base64: %w", key, err))
	}
	return b
}
