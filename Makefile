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
