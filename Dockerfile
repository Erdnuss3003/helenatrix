FROM golang:1.27.1-alpine3.24 AS build
ARG HELENATRIX_VERSION=v0.9.0.0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X main.version=${HELENATRIX_VERSION}" -o /out/helenatrix-server ./cmd/helenatrix-server

FROM alpine:3.24.1
COPY LICENSE /usr/share/licenses/helenatrix/LICENSE
RUN apk add --no-cache ca-certificates libcap wget && addgroup -S helenatrix && adduser -S -G helenatrix helenatrix
WORKDIR /app
COPY --from=build /out/helenatrix-server /usr/local/bin/helenatrix-server
RUN setcap cap_net_bind_service=+ep /usr/local/bin/helenatrix-server \
	&& mkdir -p /app/config /app/storage /app/uploads /app/ftp /app/external-storage /app/updates \
    && chown -R helenatrix:helenatrix /app
USER helenatrix
EXPOSE 69/udp 21/tcp 2222/tcp 8081/tcp
ENTRYPOINT ["helenatrix-server"]
CMD ["-address", "0.0.0.0:69", "-api-address", "127.0.0.1:8081", "-root", "/app/storage", "-upload-root", "/app/uploads", "-config", "/app/config/helenatrix.json", "-storages", "/app/config/storages.json", "-storage-allowed-roots", "/app/storage,/app/uploads,/app/ftp,/app/external-storage", "-installation-id", "/app/config/installation-id", "-ftp-config", "/app/config/ftp.json", "-ftp-users", "/app/config/ftp-users.json", "-sftp-config", "/app/config/sftp.json"]
