# Convenience targets (macOS / Linux / Git Bash).
.PHONY: setup build build-all dev test vet web clean

setup:
	./scripts/setup.sh

build:
	./scripts/build.sh

build-all:
	./scripts/build.sh --all

web:
	cd web && npm run build

dev:
	@echo "API on :7654, UI on :5173"
	@(go run ./cmd/kleos serve --no-browser --data ./data &) ; cd web && npm run dev

test:
	go test ./...

vet:
	go vet ./...
	cd web && npm run typecheck

clean:
	rm -rf dist web/dist/assets web/dist/index.html
