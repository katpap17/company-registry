# Companies service

A Go microservice for managing companies. 

## Requirements

- Go 1.27.5 or newer
- make

## Run

## Configuration

Settings are in `config.yaml`. An environment variable wins over the file.

| Setting | Environment variable | Values |
| --- | --- | --- |
| `http.addr` | | Address and port to listen on, such as `:8080` |
| `http.read_timeout` | | Longest time to read a request, such as `5s` |
| `http.write_timeout` | | Longest time to answer a request, such as `10s` |
| `http.shutdown_timeout` | | How long to wait for open requests when stopping, such as `15s` |
| `log.level` | `LOG_LEVEL` | `debug`, `info`, `warn` or `error` |

## Development

| Command | What it does |
| --- | --- |
| `make fmt` | Formats the code |
| `make lint` | Checks the formatting and runs `go vet` |
| `make test` | Runs the unit tests |
