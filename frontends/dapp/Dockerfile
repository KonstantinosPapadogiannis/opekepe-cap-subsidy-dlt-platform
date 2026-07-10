# ── Build stage: compile the Vite SPA ─────────────────────────────────────────
FROM node:22-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY . .
# Injected by the compose that builds this image. Defaults suit the same-origin
# nginx proxy below (VITE_API_BASE=/api), so the SPA never needs CORS.
ARG VITE_API_BASE=/api
ARG VITE_MOCK_MODE=false
ENV VITE_API_BASE=${VITE_API_BASE} VITE_MOCK_MODE=${VITE_MOCK_MODE}
RUN npm run build

# ── Runtime stage: nginx serves the SPA + reverse-proxies /api ────────────────
FROM nginx:1.27-alpine
# Rendered at container start by the nginx image's envsubst, substituting
# $SERVER_NAME and $BACKEND_UPSTREAM from the environment (see nginx.conf).
COPY nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 443
