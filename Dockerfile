# syntax=docker/dockerfile:1

# --- Go binary (UI assets, lang and templates are embedded) ----------------
FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/server .

# --- Runtime ---------------------------------------------------------------
FROM alpine:3.22
# pg_dump / mysqldump for `app:backup` (feature "backup"); pg_dump must be
# at least the Postgres server's major version (compose runs 17).
RUN apk add --no-cache ca-certificates tzdata su-exec postgresql17-client mariadb-client \
	&& addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app
WORKDIR /app
COPY --from=server /out/server ./server
COPY docker/entrypoint.sh ./entrypoint.sh
# The server runs as "app" (uid 10001); the entrypoint starts as root only
# to hand storage/ (a volume, possibly created by an older root image) over.
RUN mkdir -p storage && chown app:app storage && chmod +x entrypoint.sh
ENV APP_HOST=0.0.0.0 APP_PORT=3000
EXPOSE 3000
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
	CMD wget -qO- "http://127.0.0.1:${APP_PORT}/up" >/dev/null || exit 1
ENTRYPOINT ["./entrypoint.sh"]
CMD ["./server"]
