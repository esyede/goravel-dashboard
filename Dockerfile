# syntax=docker/dockerfile:1

# Build: one static binary with the UI assets, templates and translations
# embedded (the generated templ code is committed, so no codegen here).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X goravel/app/support.AppVersion=${VERSION}" -o /out/server . \
	&& mkdir -p /out/storage

# Run: no shell or package manager, CA certificates and time zones only,
# as an unprivileged user. storage/ (logs, local uploads, SQLite) is the
# only writable path: mount a volume there, or use S3 and a server database.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build --chown=65532:65532 /out/storage /app/storage
ENV APP_ENV=production \
	APP_HOST=0.0.0.0 \
	APP_PORT=3000 \
	LOG_STDOUT=true
EXPOSE 3000
VOLUME ["/app/storage"]
# Configure with environment variables (APP_KEY, APP_URL, DB_*, …); give the
# container 75s to stop (docker run --stop-timeout 75) so jobs can finish.
# Probes: GET /up (alive) and /ready (take traffic).
ENTRYPOINT ["/app/server"]
