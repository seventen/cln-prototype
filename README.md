# CLN Config Updater Prototype

## Requirements

- Go 1.24.1 or newer in the 1.24.x series for building or running from source

The Raspberry Pi target described in the exercise uses Go 1.24.1. This module is pinned to `go 1.24.1` in `go.mod`. Local development was verified with Go 1.24.1, but newer Go versions should work as well.

## Local Demo Run

```sh
go run ./cmd/config-updater --mock-locker
```

The `--mock-locker` flag uses a sample kiosk identity instead of calling the real local LockerServer3 endpoint. This makes the prototype easy to run on a development machine.

The command writes:

- `apps/touchscreen/public/config.json`
- `apps/touchscreen/public/config-updater-state.json`

By default, the local state file is written next to the touchscreen config file. If `--config-path` is changed, the default state path changes with it.

The prototype first calls the updates endpoint with `Authorization` and `Accept` headers. If the updates response reports a newer config version, it then calls the config endpoint and applies the returned config.

The backend stub returns config version `18` by default. Running the command a second time should report that the remote config is unchanged, because the local state already stores version `18`.

For testing, `--stub-latest-version` can simulate a newer version on the backend:

```sh
go run ./cmd/config-updater --mock-locker --stub-latest-version 19
```

Expected result: the updates endpoint reports version `19`, the config endpoint is called, `config.json` is rewritten, and `config-updater-state.json` stores `configVersion: 19`.

## Run on Raspberry Pi from Source

```sh
go run ./cmd/config-updater
```

Without `--mock-locker`, the updater reads kiosk identity from:

```text
http://localhost:8100/identification
```

## Build

```sh
mkdir -p bin
go build -o bin/config-updater ./cmd/config-updater
```

Run the built binary locally with:

```sh
./bin/config-updater --mock-locker
```

For deployment, build a Linux ARM64 binary and copy only the executable to the Raspberry Pi. The Pi does not need Go installed when running the compiled binary.

## Prototype Structure

- `main.go`: command-line flags and the update flow
- `locker_client.go`: local LockerServer3 identification call
- `backend_stub.go`: prepared backend requests and mocked remote backend responses
- `config.go`: config schema, validation, hashing, state, and atomic file writes
- `Exercise_Notes.md`: design notes, proposed API, review notes, risks, and next steps

## Useful Flags

```sh
go run ./cmd/config-updater --help
```

- `--mock-locker`: use a sample kiosk identity locally
- `--locker-endpoint`: override the LockerServer3 identification endpoint
- `--updates-endpoint`: override the remote backend updates endpoint
- `--config-endpoint`: override the remote backend config endpoint
- `--session-jwt`: override the bearer token used for backend authorization
- `--stub-latest-version`: override the latest config version returned by the backend stub
- `--config-path`: override the touchscreen config path
- `--state-path`: override the local updater state path. If omitted, the state file is written next to `--config-path`
