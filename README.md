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
| `log.level` | `LOG_LEVEL` | `debug`, `info`, `warn` or `error` |

## Development

| Command | What it does |
| --- | --- |
| `make fmt` | Formats the code |
| `make lint` | Checks the formatting and runs `go vet` |
| `make test` | Runs the unit tests |
