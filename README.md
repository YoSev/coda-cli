# coda-cli

command line interface for [coda workflow engine](https://github.com/yosev/coda)

## serve: run an agent

`coda serve` starts an http server that executes coda scripts, compatible with
coda-hub's agent api. Point the coda designer at it ("Agent" next to Run) to run
drafts on your machine:

```sh
coda serve                          # http://127.0.0.1:8091/coda/j
coda serve --port 9000 --auth u:p   # agent url: http://u:p@127.0.0.1:9000/coda/j
coda serve --host 0.0.0.0           # reachable from other machines
```

| endpoint | |
|---|---|
| `POST /coda/j` | execute a json script, responds with the result |
| `POST /coda/y` | execute a yaml script, responds with the result |
| `GET /api/v1/version` | cli and engine version (the designer's "Test" button) |

A failed execution answers `403` with `{"error": "failed to execute coda", "message": "..."}`.
CORS is open to every origin. Flags: `--host`, `--port`, `--auth user:pass` (or
`CODA_AUTH`), `--max-body`, `--timeout`, `--quiet` (no access log).

The agent runs scripts with your user's permissions (`os.exec`, `file.*`, ...): keep it
on 127.0.0.1 unless you set `--auth`.

## logging

Logs go to stderr through [debugo](https://github.com/yosev/debugo), with namespaces
`<level>:coda:cli:<area>` (areas: `app`, `http`, `script`). Choose what is printed with
`--debug` or `DEBUG`, e.g. `--debug '*:coda:*'` for everything including debug, or
`--debug 'error:*,warn:*'`. Default: `*:coda:*,-debug:*`. `--debug-format json` (or
`DEBUG_FORMAT=json`) prints json lines.

## development

```sh
make build          # _bin/coda
make install        # into GOBIN / GOPATH/bin
make test           # go test -race
make lint           # golangci-lint (.golangci.yml)
make snapshot       # all release archives via goreleaser, into dist/
```

Pushing a `v*` tag runs CI (tests, lint, govulncheck) and then goreleaser, which
publishes the GitHub release; the published release updates the homebrew tap.
