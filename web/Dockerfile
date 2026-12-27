# Image of the web frontend. The build context is this directory.
FROM node:26.13.1-alpine3.24 AS build
WORKDIR /src

COPY package.json package-lock.json ./
RUN npm ci

COPY . .
RUN npm run build

# Runs as UID 101.
FROM nginxinc/nginx-unprivileged:1.31.7-alpine-slim
# The base image lags behind the Alpine security fixes.
USER root
RUN apk upgrade --no-cache
USER 101
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 5173
HEALTHCHECK --interval=5s --timeout=3s --retries=10 \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:5173/healthz"]
