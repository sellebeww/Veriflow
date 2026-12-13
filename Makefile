# SPDX-License-Identifier: MIT
# Copyright (c) 2026 Vassel Goleyu

.PHONY: check test test-postgres lint build spike-bundle audit-oracle

GO_DIRS := core server cmd internal
GO_PACKAGES := $(addprefix ./,$(addsuffix /...,$(GO_DIRS)))

check: lint test build

test:
	go test -count=1 $(GO_PACKAGES)
	npm --prefix web test

test-postgres:
	@test -n "$$VERIFLOW_TEST_DATABASE_URL" || { echo "Set VERIFLOW_TEST_DATABASE_URL for the PostgreSQL integration suite." >&2; exit 1; }
	go test -v -count=1 ./server/...

audit-oracle:
	python3 scripts/audit_oracle.py

lint:
	golangci-lint fmt --diff $(GO_DIRS)
	golangci-lint run $(GO_PACKAGES)
	npm --prefix web run lint
	npm --prefix web run format
	npm --prefix web run typecheck
	node scripts/check-contrast.mjs
	node scripts/check-tokens.mjs
	node scripts/check-em-dash.mjs
	npm --prefix web run lint:ui

build:
	go build -trimpath -o bin/veriflow-server ./cmd/veriflow-server
	go build -trimpath -o bin/veriflow-verify ./cmd/veriflow-verify
	npm --prefix web run build
	node scripts/check-local-html.mjs
	npm --prefix web run verify:bundle

spike-bundle:
	npm --prefix web run spike:bundle

.PHONY: cli-release
cli-release:
	@set -e; for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
	  os=$${target%/*}; arch=$${target#*/}; ext=""; \
	  if [ "$$os" = windows ]; then ext=".exe"; fi; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -o "bin/veriflow-verify-$$os-$$arch$$ext" ./cmd/veriflow-verify; \
	done
