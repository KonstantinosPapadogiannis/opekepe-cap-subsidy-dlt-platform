SHELL := /usr/bin/env bash
ROOT  := $(shell cd .. && pwd)

.PHONY: test-unit test-static test-security test-smoke test-integration test-e2e test-regression test-all test-full-down

# ── δεν χρειάζονται το stack πάνω ──────────────────────────────────────────
test-unit:
	cd unit/chaincodes && go test ./...
	cd unit/backends && go test ./...
	npx vitest run unit/frontend
	cd "$(ROOT)/backends" && go test ./internal/... # τεκμηριωμένη εξαίρεση, βλ. unit/README.md

test-static:
	./static-analysis/run.sh

test-security:
	./security/dependency-scan.sh
	./security/gosec.sh

# ── χρειάζονται το stack πάνω (reuse-if-running, βλ. harness/stack.sh) ────
test-smoke:
	./harness/stack.sh up
	./smoke/smoke_test.sh

test-integration:
	./harness/stack.sh up
	cd integration && go test ./... -v

test-e2e:
	./harness/stack.sh up
	cd e2e && npx playwright test

test-regression:
	./harness/stack.sh up
	npx vitest run regression

test-all: test-unit test-static test-security test-smoke test-integration test-e2e test-regression

# Ρητό teardown — ΠΟΤΕ δεν καλείται αυτόματα από τα παραπάνω targets.
test-full-down:
	./harness/stack.sh down
