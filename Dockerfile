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
