# lag claude: design addendum

Extends [2026-11-28-lag-design.md](2026-11-28-lag-design.md). That design stands unless this one overrides it.

## Intent

The user doesn't type commands; Claude Code runs them. `lag run` can't wrap what an agent runs, so it measures nothing the user cares about. Claude Code already logs every tool call with timestamps. `lag claude` reads those logs and reports how long each tool and command takes, so you can see what slows the agent's edit-and-test loop.

`hyperfine` and `atuin` only see commands a person types in a shell. This is the gap `lag` fills.

## Interface

```
lag claude [--since 7d] [--by tool|cmd] [--dir PATH] [--json]
```

- `--since`: same syntax and previous-window comparison as `lag report`. Default `7d`.
- `--by tool` (default): one row per tool name (`Bash`, `PowerShell`, `Edit`, `Agent`, ...).
- `--by cmd`: for `Bash` and `PowerShell`, one row per first word of the command (`go`, `git`, `npm`). Other tools keep their tool name.
- `--dir`: log root. Default `<home>/.claude/projects`. The builder confirms the default on Windows and WSL.
- Output reuses `report.Row`, `WriteText`, and `WriteJSON`. Rows add a `PROMPTED` count (see "Waiting on you").

## What the logs contain (checked on this machine, 2026-11-29)

- 46 session files, one JSON object per line. One 6 MB file held 130 tool calls.
- A `tool_use` block (`id`, `name`, `input`) sits in an `assistant` row with a `timestamp`.
- The matching `tool_result` block (`tool_use_id`) sits in a `user` row with its own `timestamp` and a `permissionDecision` object, for example `{"decision":"accept","source":"config"}`.
- Duration = result timestamp minus use timestamp.
- About 8 rows of each kind lacked a timestamp.
- `toolUseResult` has no duration field for `Bash`, so timestamp pairing is the only method.

## Goals

- Pair tool calls by id and report p50, p95, count, and change per group.
- Work today on existing logs, with no hooks, wrappers, or settings changes.
- Run fast on dozens of files and hundreds of MB, streaming line by line.

## Non-goals

- No Claude Code hooks and no edits to Claude Code settings.
- No token, cost, or model analysis in v1.
- No other agents' logs (Codex, Cursor) in v1.
- No network access and no upload.
- No per-person ranking or scoring. The report says what is slow, not who.

## Anti-goals

- Printing, storing, or committing any prompt, file content, command argument, or tool output from the logs.
- Reporting your own thinking time as tool latency.

## Privacy rules

- Read only: row `type`, `timestamp`, `permissionDecision.source`, and per content block `type`, `id`, `name`, `tool_use_id`, plus the first word of `input.command`.
- Never print or retain other fields.
- Tests use synthetic fixtures. Don't commit real log excerpts.

## Waiting on you

The gap between a tool call and its result includes any permission prompt you answered. In one sample, `AskUserQuestion` showed a 70-second median that is human time.

- Always exclude `AskUserQuestion` from percentiles.
- Count a call as `prompted` when `permissionDecision.source` is anything other than `config`, and leave it out of p50 and p95. Show the count in `PROMPTED`.
- **Confirmed (2026-11-30, aggregate counts over 46 logs, 3991 decisions):** `accept`/`config` 3968, `accept`/`user_temporary` 22 (hand-approved once), `reject`/`config` 1. The rule holds: `source` other than `config` means a prompt. Rejected calls are dropped by `decision`.

## Constraints

- Go standard library only.
- No line-length limit when reading (the earlier review caught a 1 MiB scanner limit).
- Skip malformed lines, unpaired `tool_use` rows, rows without timestamps, and negative durations. Don't fail.
- The WAIT column is meaningless here (no CPU data). `lag claude` must not print it.
- A missing or empty log directory prints `no Claude Code logs found at <path>` and exits 0.

## Approaches

1. **Read transcripts (chosen).** Zero setup, retroactive, no config change. Cost: the log format is undocumented and can change.
2. **Claude Code hooks (`PreToolUse` and `PostToolUse`).** Official extension point, so more stable. Cost: edits your settings, records nothing from before, and needs a stable pairing id in the hook payload that I haven't verified.
3. **Both.** Transcripts first, hooks later if the format breaks. Deferred.

## Decided by you

- Build `lag claude`, reading transcripts.

## My calls (change any of them)

- Group by tool name by default, and by first command word with `--by cmd`.
- Exclude prompted calls from percentiles instead of subtracting an estimate of your reaction time.
- Defer cost and token analysis.

## Tests (synthetic fixtures)

- Paired call yields the right duration.
- Missing timestamp, unpaired `tool_use`, malformed line, and negative duration are each skipped.
- A prompted call is counted and excluded from percentiles.
- `AskUserQuestion` never appears in percentiles.
- A 1.1 MB line doesn't stop the run.
- `--by cmd` groups `go test` and `go build` under `go`.
- Empty directory prints the not-found message and exits 0.
- Output contains no command arguments or file content.

## Left to the builder

- Package layout, for example `internal/claudelog`.
- How to share `report.Row` without the WAIT field.
- Column layout for `PROMPTED`.
