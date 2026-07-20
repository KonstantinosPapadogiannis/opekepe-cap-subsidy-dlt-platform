# ═══════════════════════════════════════════════════════════════════════════════
# OBSERVER portal — EU Observer Vite SPA (OIDC via Keycloak, read-only views).
#
# Each portal owns its OWN Dockerfile so recipes can diverge per org. Build
# CONTEXT is this app dir (package.json, src, nginx.conf live here).
#
#   build stage   → compile the Vite bundle (npm ci + npm run build)
#   runtime stage → nginx serves /dist and reverse-proxies /api → the euobserver backend
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage: compile the Vite SPA ─────────────────────────────────────────
FROM node:22-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY . .
# Injected by the compose that builds this image. VITE_API_BASE=/api keeps the SPA
# same-origin behind the nginx proxy (no CORS). VITE_KEYCLOAK_URL bakes the OIDC
# issuer so the browser starts auth against the right realm.
ARG VITE_API_BASE=/api
ARG VITE_MOCK_MODE=false
ARG VITE_KEYCLOAK_URL
ENV VITE_API_BASE=${VITE_API_BASE} \
    VITE_MOCK_MODE=${VITE_MOCK_MODE} \
    VITE_KEYCLOAK_URL=${VITE_KEYCLOAK_URL}
RUN npm run build

# ── Runtime stage: nginx serves the SPA + reverse-proxies /api ────────────────
FROM nginx:1.27-alpine
RUN apk upgrade --no-cache
COPY nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 443
