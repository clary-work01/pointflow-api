package dbtest

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/clary-work01/pointflow-api/internal/infra/db"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB 連到測試庫，回傳「不包交易」的 *gorm.DB。
// 沒設 TEST_DATABASE_URL 就 Skip：沒有 DB 的環境 `go test ./...` 只會跑 unit test。
func DB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set: skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	gormDB, err := db.NewMySQL(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}

	sqlDB, _ := gormDB.DB()
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	// 測試會刻意製造 1062，關掉 gorm 自己的 log 免得洗版
	return gormDB.Session(&gorm.Session{Logger: logger.Discard})
}
