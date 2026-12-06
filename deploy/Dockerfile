# syntax=docker/dockerfile:1

# --- 1. Build the SPA -------------------------------------------------------
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- 2. Build the Go binary (SPA embedded) ----------------------------------
FROM golang:1.27-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN go build -trimpath -ldflags "-s -w" -o /out/app ./cmd/app
RUN mkdir -p /out/data && touch /out/data/.keep && chown -R 65532:65532 /out/data

# --- 3. Minimal runtime -----------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/app /app/app
COPY --from=build --chown=65532:65532 /out/data /data
ENV PORT=8080 DB_PATH=/data/app.db LOG_FORMAT=json
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=5 \
  CMD ["/app/app", "-healthcheck"]
ENTRYPOINT ["/app/app"]
