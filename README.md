# lag

`lag` times any command and shows how long your development loop makes you wait.

[![lag demo: three test runs, a build, a failing command, then lag report](docs/lag-demo.png)](docs/lag-demo.webm)

Click the image to play the 36-second demo.

You can't cut a wait you haven't measured. `lag` records each run, then reports p50 and p95 per command or tag, with the change since the previous window.

## Install

```sh
go install github.com/drymo/lag@latest
```

The repo builds with Go 1.22 and the standard library only. It runs on Windows and Linux.

## Use

Run a command through `lag`. Everything after `--` belongs to your command, and its exit code becomes `lag`'s exit code.

```sh
lag run -t test -- npm test
lag run -- go build ./...
```

Show the report. The default window is 7 days.

```sh
lag report
lag report --since 36h
lag report --json
```

Sample output:

```
KEY          RUNS  P50    P95    CHANGE  WAIT
demo         3     179ms  192ms  n/a     12%
go env GOOS  1     180ms  180ms  n/a     5%
```

| Column | Meaning |
|---|---|
| KEY | The tag if you passed `-t`, otherwise the full command |
| P50, P95 | Wall time, nearest-rank percentiles |
| CHANGE | P50 against the previous window of the same length; `n/a` when there is no previous data |
| WAIT | Share of wall time not spent on CPU (user plus system), averaged per run |

## Where data lives

`lag` appends one JSON line per run to `<user config dir>/lag/runs.jsonl`. Set `LAG_FILE` to use another path. Nothing leaves your machine.

## What lag doesn't do

- It doesn't enforce budgets or fail your build. It only reports.
- It doesn't produce a productivity score. Latency covers only the time you spend waiting.
- It doesn't break a run into phases such as boot or test yet. That's planned for version 2.
- It records a run only when the command starts. A program that doesn't exist, including a bad path, prints an error, exits 127, and records nothing.
- On Windows, WAIT counts CPU time of the direct child only, not the processes it spawns. A wrapper such as `npm test`, `cmd /c`, or `go build` shows close to 100% wait. On Linux, CPU time includes child processes that finished. Don't compare WAIT across the two systems.
- A child killed by a signal makes `lag` exit with 128 plus the signal number, such as 137 for SIGKILL (Linux and WSL).

## Licence

MIT.
