# syntax=docker/dockerfile:1

# --- Frontend assets -------------------------------------------------------
FROM node:22-alpine AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN rm -f public/hot && npm run build

# --- Go binary (lang, views and public/build are embedded) -----------------
FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=assets /src/public/build ./public/build
# Go-only UI prototype: templ codegen + Tailwind standalone CLI (no Node;
# the musl build of the CLI links libstdc++).
RUN apk add --no-cache libstdc++ && ./scripts/ui.sh
RUN rm -f public/hot && CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/server .

# --- Runtime ---------------------------------------------------------------
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=server /out/server ./server
COPY docker/entrypoint.sh ./entrypoint.sh
RUN mkdir -p storage && chmod +x entrypoint.sh
ENV APP_HOST=0.0.0.0 APP_PORT=3000
EXPOSE 3000
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
	CMD wget -qO- "http://127.0.0.1:${APP_PORT}/up" >/dev/null || exit 1
ENTRYPOINT ["./entrypoint.sh"]
CMD ["./server"]
