# Stage 1: Build embedded Web UI
FROM node:24-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go single binary
FROM golang:1.24-alpine AS go-builder
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
COPY --from=web-builder /src/web/dist ./web/dist
RUN go build -trimpath -ldflags="-s -w" -o /out/api-gateway ./cmd/server

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 -H -s /sbin/nologin gateway
WORKDIR /app
COPY --from=go-builder /out/api-gateway /app/api-gateway
COPY configs/config.example.yaml /app/configs/config.example.yaml
RUN mkdir -p /app/data && chown -R gateway:gateway /app
USER gateway
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["/app/api-gateway"]
