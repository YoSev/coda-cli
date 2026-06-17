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

## worker: execute runs queued in coda-hub

`coda worker` polls [coda-hub](https://github.com/yosev/coda-hub)'s run queue every
second and executes the runs triggered there (UI, API, webhooks): it claims a run,
executes it while sending heartbeats, and reports its logs and outcome back.

```sh
export CODA_HUB_TOKEN=coda_…        # API token with the scope runs:execute
coda worker --hub http://localhost:8090
coda worker --hub https://coda.example.com -w default -w billing --concurrency 4
```

| flag | env | default | |
|---|---|---|---|
| `--hub` | `CODA_HUB_URL` | | coda-hub url (with or without `/api/v1`) |
| `--token` | `CODA_HUB_TOKEN` | | API token with `runs:execute`; prefer the env var (flags show in `ps`) |
| `--workspace`, `-w` | `CODA_HUB_WORKSPACE` | `default` | workspaces to take runs from, repeatable or comma separated |
| `--interval` | | `1s` | pause between polls while the queue is empty (no long polling) |
| `--concurrency`, `-c` | | `1` | runs executed at once |
| `--timeout` | | `5m` | maximum duration of one run, then reported as `timeout` |

- **Outcome:** a run succeeds or fails with coda's error. Coda's output (never the
  secrets) and all log entries are reported when the run ends.
- **Lost runs:** a run canceled in coda-hub, or requeued because heartbeats did not
  arrive, is stopped and not reported.
- **Stopping:** on SIGINT/SIGTERM the worker stops polling and finishes the runs it
  executes.
- **Fatal errors:** a refused token or unknown workspace ends the worker. Network
  errors are retried every interval.

Like `coda serve`, runs execute with your user's permissions (`os.exec`, `file.*`, ...).

## logging

Logs go to stderr through [debugo](https://github.com/yosev/debugo), with namespaces
`<level>:coda:cli:<area>` (areas: `app`, `http`, `script`, `worker`). Choose what is printed with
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
