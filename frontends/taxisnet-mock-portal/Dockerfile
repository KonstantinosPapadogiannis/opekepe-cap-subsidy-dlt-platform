# Minimal nginx image that proxies all traffic to AADE backend (Taxisnet OAuth UI).
FROM nginx:1.27-alpine
RUN apk upgrade --no-cache
COPY nginx.conf /etc/nginx/templates/default.conf.template
EXPOSE 80
