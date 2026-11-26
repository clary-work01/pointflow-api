include .env

# ---- App ----
.PHONY: run
run: ## 啟動 API server
	@go run ./cmd/server

# ---- Migration ----
MIGRATION_PATH =./migrations
.PHONY: migrate-create migrate-up migrate-down

migrate-create:
	@migrate create -seq -ext sql -dir $(MIGRATION_PATH) $(name) 

migrate-up:
	@migrate -path $(MIGRATION_PATH) -database "$(MIGRATE_DATEBASE_URL)" up

migrate-down:
	@migrate -path $(MIGRATION_PATH) -database "$(MIGRATE_DATEBASE_URL)" down 1

# ---- Test ----
TEST_DATABASE_URL ?= pointflow:pointflow@tcp(127.0.0.1:3306)/pointflow_test?parseTime=true&loc=UTC
TEST_MIGRATE_URL  ?= mysql://pointflow:pointflow@tcp(127.0.0.1:3306)/pointflow_test

.PHONY: test test-db test-integration test-db-drop test-db-reset
test: ## 只跑 unit（integration 會自動 skip）
	@go test -race -count=1 ./...

test-db: ## 建測試庫並跑 migration（只要跑一次）
	@docker compose exec mysql mysql -uroot -ppointflow -e \
	  "CREATE DATABASE IF NOT EXISTS pointflow_test; GRANT ALL ON pointflow_test.* TO 'pointflow'@'%';"
	@migrate -path $(MIGRATION_PATH) -database "$(TEST_MIGRATE_URL)" up

test-integration:
	@TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -count=1 -v ./internal/...

test-db-drop: ## 刪除測試庫
	@docker compose exec mysql mysql -uroot -ppointflow -e \
	  "DROP DATABASE IF EXISTS pointflow_test;"

test-db-reset: test-db-drop test-db ## 刪掉測試庫並重建

# ---- Seed ----
.PHONY: seed db-reset

seed: ## 建立開發用假資料（可重複執行）
	@go run ./cmd/seed

db-reset: ## 清空 dev DB → 重跑所有 migration → seed
	@migrate -path $(MIGRATION_PATH) -database "$(MIGRATE_DATEBASE_URL)" down -all
	@migrate -path $(MIGRATION_PATH) -database "$(MIGRATE_DATEBASE_URL)" up
	@go run ./cmd/seed