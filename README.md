# Companies service

A Go microservice for managing companies. 

## Requirements

- Go 1.27.5 or newer
- make
- OpenSSL, to create the local keys
- Docker with Compose 2

## Run

## Configuration

Settings are in `config.yaml`. An environment variable wins over the file.

| Setting | Environment variable | Values |
| --- | --- | --- |
| `http.addr` | | Address and port to listen on, such as `:8080` |
| `http.read_timeout` | | Longest time to read a request, such as `5s` |
| `http.write_timeout` | | Longest time to answer a request, such as `10s` |
| `http.shutdown_timeout` | | How long to wait for open requests when stopping, such as `15s` |
| `database.max_connections` | | Most database connections open at once, such as `10` |
| `database.query_timeout` | | Longest time for one query, such as `3s` |
| | `DATABASE_URL` (required) | Database address, such as `postgres://user:pass@db:5432/companies` |
| | `JWT_PUBLIC_KEY_FILE` (required) | File with the public key that checks tokens, such as `/keys/public.pem` |
| | `JWT_ISSUER` (required) | Who must have issued the tokens, such as `companies-dev` |
| | `JWT_AUDIENCE` (required) | Who the tokens must be for, such as `companies-api` |
| `log.level` | `LOG_LEVEL` | `debug`, `info`, `warn` or `error` |

## Development

| Command | What it does |
| --- | --- |
| `make dev-keys` | Creates the local key pair |
| `make up` | Builds and starts everything |
| `make down` | Stops everything and keeps the data |
| `make token` | Prints a token for local use, valid for one hour |
| `make events` | Shows events as they arrive in Kafka. Stops with Ctrl+C |
| `make fmt` | Formats the code |
| `make lint` | Checks the formatting and runs `go vet` |
| `make test` | Runs the unit tests |
| `make test-integration` | Runs all tests, including the integration tests, which need Docker |
| `make test-clean` | Removes test containers left behind by a stopped run |
