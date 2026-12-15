.PHONY: dev-api dev-worker crawl-usage-latest dev-web build build-api build-worker build-crawler build-migrate build-web test test-go test-web db-tunnel db-tunnel-status db-tunnel-stop db-up db-down migrate-pg docker-build docker-build-api docker-build-worker docker-build-web docker-up docker-down ghcr-push ghcr-push-api ghcr-push-worker ghcr-push-web

-include backend/.env
ifdef DATABASE_URL
export DATABASE_URL
endif
ifdef TEST_DATABASE_URL
export TEST_DATABASE_URL
endif
ifdef DB_SSH_HOST
export DB_SSH_HOST DB_SSH_USER DB_SSH_PORT DB_SSH_KEY DB_SSH_LOCAL_PORT DB_SSH_REMOTE_HOST DB_SSH_REMOTE_PORT
endif

DEFAULT_DATABASE_URL := postgres://localdex_test:localdex_test@127.0.0.1:5433/localdex_test?sslmode=disable
EFFECTIVE_DATABASE_URL = $(if $(DATABASE_URL),$(DATABASE_URL),$(DEFAULT_DATABASE_URL))
GHCR_OWNER   ?= fakedplains
IMAGE_TAG    ?= latest
DOCKER_PLAT  ?= linux/amd64

# 自动管理连接远程测试库的 SSH 隧道（在 backend/.env 配置 DB_SSH_HOST 后生效；未配置时自动跳过）
db-tunnel:
	@./scripts/ensure-db-tunnel.sh start

db-tunnel-status:
	@./scripts/ensure-db-tunnel.sh status

db-tunnel-stop:
	@./scripts/ensure-db-tunnel.sh stop

# 本地 Docker PostgreSQL（备选，无远程隧道时使用）
db-up:
	docker compose up -d db

db-down:
	docker compose stop db

# 一次性数据迁移工具：将外部 SQLite 备份导入指定 PostgreSQL 服务（自动建表 + 校验行数）
# 示例：
#   DATABASE_URL="postgres://localdex_test:<pwd>@127.0.0.1:5433/localdex_test?sslmode=disable" SQLITE_FROM=~/backups/pokemon-localdex/localdex.sqlite make migrate-pg
SQLITE_FROM ?= ../data/sqlite/localdex.sqlite
migrate-pg:
	@./scripts/ensure-db-tunnel.sh run -- sh -c 'cd backend && DATABASE_URL="$(EFFECTIVE_DATABASE_URL)" go run ./cmd/migrate --from "$(SQLITE_FROM)" --schema schema/schema.postgres.sql'

# 本地开发（自动启动断线重连 SSH 隧道并连接远程测试 PostgreSQL；退出服务时自动关闭隧道）
dev-api:
	@./scripts/ensure-db-tunnel.sh run -- sh -c 'cd backend && go build -o /tmp/localdex-api-dev ./cmd/api && DATABASE_URL="$(EFFECTIVE_DATABASE_URL)" exec /tmp/localdex-api-dev'

# 本地开发（独立后台定时任务服务，提供 :3031 /healthz, /status & POST /trigger；退出时自动关闭隧道）
dev-worker:
	@./scripts/ensure-db-tunnel.sh run -- sh -c 'cd backend && go build -o /tmp/localdex-worker-dev ./cmd/worker && DATABASE_URL="$(EFFECTIVE_DATABASE_URL)" exec /tmp/localdex-worker-dev'

# 手动立即执行一次最新赛季单双打使用率采集（完成后自动关闭隧道）
crawl-usage-latest:
	@./scripts/ensure-db-tunnel.sh run -- sh -c 'cd backend && DATABASE_URL="$(EFFECTIVE_DATABASE_URL)" go run ./cmd/crawler --refresh-raw usage --season latest --format all'

dev-web:
	cd frontend && npm run dev:web

# 编译构建
build: build-api build-worker build-crawler build-migrate build-web

build-api:
	cd backend && go build -o bin/localdex-api ./cmd/api

build-worker:
	cd backend && go build -o bin/localdex-worker ./cmd/worker

build-crawler:
	cd backend && go build -o bin/localdex-crawler ./cmd/crawler

build-migrate:
	cd backend && go build -o bin/localdex-migrate ./cmd/migrate

build-web:
	cd frontend && npm run build:web

build-smogon-bundle:
	node scripts/build-smogon-bundle.mjs

# 测试检查
test: test-go test-web

test-go:
	@./scripts/ensure-db-tunnel.sh run -- sh -c 'cd backend && go test -v ./...'

test-web:
	cd frontend && npm run check:web:type && npm run check:web:unit

# 本地 Docker 全套联调（docker-compose.yml）
docker-build:
	docker compose build

docker-build-api:
	docker build -f backend/Dockerfile -t pokemon-localdex-api:latest ./backend

docker-build-worker:
	docker build -f backend/Dockerfile.worker -t pokemon-localdex-worker:latest ./backend

docker-build-web:
	docker build -f frontend/Dockerfile -t pokemon-localdex-web:latest ./frontend

docker-up:
	docker compose up -d

docker-down:
	docker compose down

# 手动交叉编译并推送 linux/amd64 生产镜像至 GHCR（需先 docker login ghcr.io）
ghcr-push: ghcr-push-api ghcr-push-worker ghcr-push-web

ghcr-push-api:
	docker buildx build --platform $(DOCKER_PLAT) -f backend/Dockerfile -t ghcr.io/$(GHCR_OWNER)/pokemon-localdex-api:$(IMAGE_TAG) --push ./backend

ghcr-push-worker:
	docker buildx build --platform $(DOCKER_PLAT) -f backend/Dockerfile.worker -t ghcr.io/$(GHCR_OWNER)/pokemon-localdex-worker:$(IMAGE_TAG) --push ./backend

ghcr-push-web:
	docker buildx build --platform $(DOCKER_PLAT) -f frontend/Dockerfile -t ghcr.io/$(GHCR_OWNER)/pokemon-localdex-web:$(IMAGE_TAG) --push ./frontend
