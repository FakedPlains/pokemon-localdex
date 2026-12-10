# ==============================================================================
# Stage 1: Build Frontend Web SPA (React 18 + Vite)
# Build context: ./frontend
#   docker build -f frontend/Dockerfile -t pokemon-localdex-web ./frontend
# ==============================================================================
FROM node:22-alpine AS web-builder

WORKDIR /src/frontend

ARG VITE_API_BASE_URL=""
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}

COPY package.json ./
COPY web/package.json ./web/
COPY miniprogram/package.json ./miniprogram/
COPY shared-types/package.json ./shared-types/

RUN npm install --workspace=@pokemon-localdex/store-types --workspace=@pokemon-localdex/web --include-workspace-root=false --no-audit --no-fund

COPY shared-types ./shared-types
COPY web ./web

RUN npm run build -w @pokemon-localdex/web

# ==============================================================================
# Stage 2: Nginx Static SPA + Optional /api Reverse Proxy Runtime
# ==============================================================================
FROM nginx:1.27-alpine

COPY --from=web-builder /src/frontend/dist /usr/share/nginx/html
COPY nginx.conf.template /etc/nginx/templates/default.conf.template

ENV API_UPSTREAM=api:3030 \
    NGINX_ENVSUBST_FILTER=^API_UPSTREAM$

EXPOSE 80

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1/healthz || exit 1
