FROM golang:1.27.5-alpine3.25 AS build-api
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/api ./cmd/api
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api

# The tags leave out the databases that this project does not use.
FROM golang:1.27.5-alpine3.25 AS build-goose
RUN CGO_ENABLED=0 GOBIN=/out go install \
    -tags='no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' \
    github.com/pressly/goose/v3/cmd/goose@v3.30.2

# Creates and updates the database tables, then stops.
FROM alpine:3.25.1 AS migrate
COPY --from=build-goose /out/goose /usr/local/bin/goose
COPY migrations /migrations
ENV GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=/migrations
USER 65532:65532
ENTRYPOINT ["goose"]
CMD ["up"]

FROM alpine:3.25.1 AS api
WORKDIR /app
COPY --from=build-api /out/api ./api
COPY config.yaml ./
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["./api"]
