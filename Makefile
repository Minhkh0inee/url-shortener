.PHONY: help run build test test-cover tidy add up down web-dev web-build run-fe

APP_NAME := url-shortener
CMD_PATH := ./cmd
BIN_DIR  := ./bin

# Load biến môi trường từ .env nếu file tồn tại
ifneq (,$(wildcard .env))
	include .env
	export
endif

help:
	@echo "Các lệnh có sẵn:"
	@echo "  make run              Chạy server từ ./cmd/main.go"
	@echo "  make build            Build binary vào $(BIN_DIR)/$(APP_NAME)"
	@echo "  make add PKG=<path>   Thêm package mới và dọn dẹp go.mod/go.sum"
	@echo "  make test             Chạy toàn bộ unit/integration test"
	@echo "  make test-cover       Chạy test kèm race detector và coverage"
	@echo "  make tidy             Đồng bộ và dọn dẹp go.mod / go.sum"
	@echo "  make up               Bật DB & Redis bằng Docker Compose"
	@echo "  make down             Tắt DB & Redis"
	@echo "  make run-fe           Chạy frontend dev server (Vite)"

run:
	go run $(CMD_PATH)

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(APP_NAME) $(CMD_PATH)

# Ví dụ: make add PKG=github.com/redis/go-redis/v9
add:
	@if [ -z "$(PKG)" ]; then \
		echo "Thiếu tham số PKG. Ví dụ: make add PKG=github.com/google/uuid"; \
		exit 1; \
	fi
	go get $(PKG)
	go mod tidy

test:
	go test -v ./...

test-cover:
	go test -race -cover ./...

tidy:
	go mod tidy

up:
	docker compose up -d

down:
	docker compose down

web-dev:
	npm --prefix frontend run dev

web-build:
	npm --prefix frontend run build

run-fe: web-dev