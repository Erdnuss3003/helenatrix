FROM golang:1.27.1-alpine3.24 AS gosu-build
ARG GOSU_COMMIT=6456aaa
RUN GOBIN=/out CGO_ENABLED=0 go install "github.com/tianon/gosu@${GOSU_COMMIT}"

FROM mariadb:11.4.13-noble
COPY LICENSE /usr/share/licenses/helenatrix/LICENSE
COPY --from=gosu-build /out/gosu /usr/local/bin/gosu
