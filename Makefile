PROTOC_FLAGS ?=
PROTO_FILE := ledger/v1/ledger.proto
PROTO_MODULE := github.com/Glide28/go_hw_10/gateway/ledger/v1
GOOSE := go run github.com/pressly/goose/v3/cmd/goose@v3.26.0
GOOSE_DIR := ledger/migrations
EXE := $(if $(filter Windows_NT,$(OS)),.exe)

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -o ./bin/gateway$(EXE) ./gateway/cmd/gateway
	go build -o ./bin/ledger$(EXE) ./ledger/cmd/ledger

test:
	go test ./gateway/... ./ledger/...

migrate-up migrate-down:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	  : "$${DATABASE_URL:?Set DATABASE_URL in .env}"; \
	  GOOSE_DRIVER=postgres GOOSE_DBSTRING="$$DATABASE_URL" $(GOOSE) -dir $(GOOSE_DIR) $(subst migrate-,,$@)

compose-up:
	docker compose up --build -d --wait

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway ledger db

proto:
	protoc -I proto $(PROTOC_FLAGS) --go_out=ledger --go_opt=paths=source_relative --go-grpc_out=ledger --go-grpc_opt=paths=source_relative proto/$(PROTO_FILE)
	protoc -I proto $(PROTOC_FLAGS) --go_out=gateway --go_opt=paths=source_relative --go_opt=M$(PROTO_FILE)=$(PROTO_MODULE) --go-grpc_out=gateway --go-grpc_opt=paths=source_relative --go-grpc_opt=M$(PROTO_FILE)=$(PROTO_MODULE) proto/$(PROTO_FILE)
