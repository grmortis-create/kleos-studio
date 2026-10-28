# Kleos Studio - container image (for a shared team server / VPS).
#   docker compose up -d      then open http://<server>:7654
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
COPY CHANGELOG.md /src/CHANGELOG.md
RUN npm run build

FROM golang:1.27-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=1.0.0
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/kleos ./cmd/kleos

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata yt-dlp && adduser -D -u 10001 kleos
USER kleos
WORKDIR /app
COPY --from=go /out/kleos /app/kleos
ENV KLEOS_DATA=/data KLEOS_HOST=0.0.0.0 KLEOS_PORT=7654 KLEOS_NO_BROWSER=1
VOLUME ["/data"]
EXPOSE 7654
ENTRYPOINT ["/app/kleos"]
CMD ["serve"]
