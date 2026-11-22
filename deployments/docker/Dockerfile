# ============================================================
# Stage 1: Build
# ============================================================
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /build

# Кэширование модулей
COPY go.mod go.sum ./
RUN go mod download

# Копирование исходников
COPY . .

# Сборка с CGO disabled (static binary)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-w -s -X main.Version=${GIT_SHA:-dev}" \
    -o /bin/server cmd/server/main.go

# Сборка migrate CLI
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -o /bin/migrate cmd/migrate/main.go
	
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/migrate-all       cmd/migrate-all/main.go
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/tenant-provision  cmd/tenant-provision/main.go
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/seed-credentials  cmd/seed-credentials/main.go
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/maintenance       cmd/maintenance/main.go

# ============================================================
# Stage 2: Runtime (distroless)
# ============================================================
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /bin/server /server
COPY --from=builder /bin/migrate /migrate
COPY --from=builder /build/migrations /migrations
COPY --from=builder /build/assets /assets
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /bin/migrate-all      /migrate-all
COPY --from=builder /bin/tenant-provision /tenant-provision
COPY --from=builder /bin/seed-credentials /seed-credentials
COPY --from=builder /bin/maintenance      /maintenance

USER nonroot:nonroot

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/server", "-healthcheck"]

ENTRYPOINT ["/server"]