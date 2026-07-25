# ═══════════════════════════════════════════════════════════════════════════════
# FARMER portal — public Vite SPA. NO auth: this app does NOT use Keycloak, so it
# has its own (auth-less) recipe — hence a separate Dockerfile from the org
# portals. Build CONTEXT is this app dir (package.json, src, nginx.conf live here).
#
#   build stage   → compile the Vite bundle (npm ci + npm run build)
#   runtime stage → nginx serves /dist and reverse-proxies /api → the OPEKEPE backend
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage: compile the Vite SPA ─────────────────────────────────────────
FROM node:22-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY . .
# VITE_API_BASE=/api keeps the SPA same-origin behind the nginx proxy (no CORS).
# No VITE_KEYCLOAK_URL: this portal has no login flow.
ARG VITE_API_BASE=/api
ARG VITE_MOCK_MODE=false
ARG VITE_DIPLOMA_GATE_ENABLED=false
ENV VITE_API_BASE=${VITE_API_BASE} \
    VITE_MOCK_MODE=${VITE_MOCK_MODE} \
    VITE_DIPLOMA_GATE_ENABLED=${VITE_DIPLOMA_GATE_ENABLED}
RUN npm run build

# ── Runtime stage: nginx serves the SPA + reverse-proxies /api ────────────────
FROM nginx:1.27-alpine
RUN apk upgrade --no-cache
COPY nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 443
