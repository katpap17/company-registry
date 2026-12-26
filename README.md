# Companies service

A Go microservice that creates, reads, changes and deletes companies. 

## Requirements

- Go 1.27.5 or newer
- make
- OpenSSL, to create the local keys
- Docker with Compose 2

## Run

```sh
make dev-keys   # once, creates the keys for local tokens
make up         # starts Postgres, Kafka and the service on port 8080
```

`make down` stops everything and keeps the companies.

## Try it

Get a token.

```sh
TOKEN=$(make -s token)
```
To see the events, run `make events` in a second terminal before you make changes. 

Create a company:

```sh
curl -i localhost:8080/v1/companies -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"name":"Acme","description":"Makes everything","employees":25,"registered":true,"type":"NonProfit"}'
```

Copy the `id` from the answer:

```sh
ID=paste-the-id-here
```

Get, patch and delete it:

```sh
curl -i localhost:8080/v1/companies/$ID
curl -i -X PATCH localhost:8080/v1/companies/$ID -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/merge-patch+json" -d '{"employees":50}'
curl -i -X DELETE localhost:8080/v1/companies/$ID -H "Authorization: Bearer $TOKEN"
```

All requests and errors are described in [api/openapi.yaml](api/openapi.yaml).

## Test

```sh
make test               # unit tests
make test-integration   # all tests, with their own Postgres and Kafka in Docker
```

You do not need to run `make up` first. The integration tests start their own containers and remove them afterwards. They use other ports than `make up`, so both can run at the same time.

## Configuration

Settings are in `config.yaml`. Secrets and values that differ between environments come from environment variables. If a setting has both, the environment variable wins.

| Setting | Environment variable | Values |
| --- | --- | --- |
| `http.addr` | | Address and port to listen on, such as `:8080` |
| `http.read_timeout` | | Longest time to read a request, such as `5s` |
| `http.write_timeout` | | Longest time to answer a request, such as `10s` |
| `http.shutdown_timeout` | | How long to wait for open requests when stopping, such as `15s` |
| `database.max_connections` | `DATABASE_MAX_CONNECTIONS` | Most database connections open at once, at least 2, such as `10` |
| `database.query_timeout` | | Longest time for one query, such as `3s` |
| `kafka.topic` | `KAFKA_TOPIC` | Where the events go, such as `companies.events.v1` |
| `kafka.send_timeout` | | Longest time to send one event, such as `5s` |
| `outbox.poll_interval` | | How often to look for new events, such as `1s` |
| `outbox.batch_size` | | Most events sent in one round, such as `100` |
| `outbox.wait_max` | | Longest wait before trying again when sending fails, such as `1m` |
| `outbox.keep_sent_for` | `OUTBOX_KEEP_SENT_FOR` | How long to keep events after they were sent, such as `168h` for 7 days |
| | `DATABASE_URL` (required) | Database address, such as `postgres://user:pass@db:5432/companies` |
| | `KAFKA_BROKERS` (required) | Kafka addresses, separated by commas, such as `kafka:9092` |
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
| `make vuln` | Looks for known security problems in Go and the libraries. |
| `make test` | Runs the unit tests |
| `make test-integration` | Runs all tests, including the integration tests, which need Docker |
| `make test-clean` | Removes test containers left behind by a stopped run |
