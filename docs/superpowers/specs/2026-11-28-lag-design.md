# lag: design

## Intent

`lag` measures how long your development loop makes you wait. You can't cut a wait time you haven't measured. The tool comes from Burke Libbey's habit of measuring first and attributing cost (see "Ruby require optimization" and "An Ontology of Developer Productivity" on notes.burke.libbey.me).

It is the first Drymo repo. It starts the habit the future infra org needs: measure, then optimize.

## Goals

- `lag run [-t TAG] -- CMD ARGS...` runs the command, passes through stdin, stdout, stderr, and the exit code, and appends one JSON line to a local file.
- Each record holds timestamp, tag, command, exit code, wall time, user CPU time, and system CPU time. Wall time minus CPU time shows waiting versus computing.
- `lag report [--since 7d]` prints count, p50, p95, and change versus the previous window, grouped by tag (or by command when no tag exists).
- Output is plain text by default and `--json` for piping.
- One static binary with no dependencies beyond the Go standard library.

## Non-goals

- No budgets, gates, or CI failures. Burke's "carrot, stick, battery" note argues that enforced limits drain team trust, so `lag` only reports.
- No daemon, network access, or telemetry. Data stays in one local file.
- No productivity score. Latency covers only the "Continuity" factor in his ontology.
- No system changes.

## Anti-goals

- A tool that nudges you toward heavier, production-like dev setups to chase parity. Faster is not always better, and the report must not imply it.

## Constraints

- Language: Go, standard library only (evaluated against Rust, Zig, Node, and shell; see Approaches).
- Platforms: Windows 11 and WSL Ubuntu-22.04, built with the same `go build`.
- Store: `<user config dir>/lag/runs.jsonl`, overridable with `LAG_FILE`.
- The wrapped command's exit code becomes `lag`'s exit code.

## Approaches

`lag` sits in front of every command it measures, so its own startup cost and its access to child CPU time decide the language.

| Language | Child CPU time | Cold start | Cross-platform build | Verdict |
|---|---|---|---|---|
| **Go (chosen)** | `os.ProcessState.UserTime` and `SystemTime` in the standard library, on Windows and Linux | A few ms | `GOOS=windows go build`, no extra toolchain | Best fit |
| Rust | Not in `std`; needs `libc` and `windows-sys` crates and `unsafe` | A few ms | Needs a linker target per OS | Same speed, more code and dependencies |
| Zig | Possible with raw OS calls | A few ms | Excellent cross-compile | Pre-1.0 standard library changes break code; fewer readers |
| TypeScript (Node) | Needs `/usr/bin/time` or native addons | 40 ms or more | Needs Node on every machine | The tool would inflate what it measures |
| Shell wrapper | `time` output differs in PowerShell, bash, and zsh | Fast | Three scripts | Can't compute percentiles cleanly |

Go 1.22.2 is already installed on the Windows machine. Rust 1.98.1 is also installed, so the choice is on merit, not availability.

## Decided by you

- Build `lag` in Go.
- Build it now.

## My calls (change any of them)

- Repo `drymo/lag` (public); module path `github.com/drymo/lag`. You are an admin of the `drymo` org, which has no public repos yet. The org becomes the home for the future Drymo repos, and a CLI has no import path to break if you transfer it later. Burke publishes under his personal account, so `GetGabed/lag` is the alternative; GitHub transfers keep redirects.
- MIT licence.
- Phase attribution (boot, require, test) is version 2. Version 1 records wall and CPU time only.
- Develop in a new folder instead of `LogoPackageBuilder`, which is empty and misnamed.

## Left to the builder

- Report layout and column widths.
- How to normalize the command into a group key when no tag exists.
- Test layout (table tests for percentile math and window comparison).
