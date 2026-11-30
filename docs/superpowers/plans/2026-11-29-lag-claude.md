# lag claude Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `lag claude`, which reads Claude Code session logs and reports p50, p95, and change per tool or command.

**Architecture:** A new `internal/claudelog` package streams `*.jsonl` logs and returns timed `Call` values. A grouping step turns calls into `store.Record` values so the existing `report.Build` computes the statistics. `report` gains options to hide the WAIT column and show a `PROMPTED` column.

**Tech Stack:** Go 1.22, standard library only.

**Spec:** `docs/superpowers/specs/2026-11-29-lag-claude-design.md` (extends `2026-11-28-lag-design.md`). Work in `D:\Workspace\drymo\lag`.

## Global Constraints

- Go standard library only.
- Read only: row `type`, `timestamp`, `permissionDecision.decision` and `.source`, and per content block `type`, `id`, `name`, `tool_use_id`, plus the first word of `input.command`. Never print or retain other fields.
- Tests use synthetic fixtures. Never commit real log excerpts.
- No line-length limit when reading.
- Skip malformed lines, unpaired `tool_use` rows, rows without timestamps, and negative durations without failing.
- `lag claude` never prints a WAIT column.
- A missing or empty log directory prints `no Claude Code logs found at <path>` and exits 0.
- Exclude `AskUserQuestion` from all statistics.
- Default log root: `<os.UserHomeDir()>/.claude/projects`; files match `<root>/*/*.jsonl`.

## Review Focus

- `cd C:\proj && go test ./...` and `Set-Location x; go build` group under `go`, not `cd` or `Set-Location`.
- A session that crashed after a `tool_use` row: the unpaired call is ignored, not reported as slow.
- A rejected permission (`decision` not `accept`): the call is excluded, not counted as a slow run.
- Two `tool_use` blocks in one assistant row (parallel calls) with results at different times: each gets its own duration by id.
- A call's age is its own `tool_use` timestamp, not the file's modified time: an old call in a recently touched file stays out of a short window.

---

### Task 1: Log reader

**Files:**
- Create: `internal/claudelog/claudelog.go`
- Test: `internal/claudelog/claudelog_test.go`

**Interfaces:**
- Produces:
  - `type Call struct { Time time.Time; Tool string; Cmd string; DurMs float64; Prompted bool }`. `Time` is the `tool_use` timestamp. `Cmd` is the first word only, empty for tools without `input.command`. `Prompted` is true when `permissionDecision.source` is present and not `config`.
  - `func DefaultRoot() string`: `<home>/.claude/projects`.
  - `func FirstWord(command string) string`: skips leading `cd <path> &&`, `cd <path>;`, `Set-Location <path>;`, `Set-Location <path> &&`, and `VAR=value ` assignments, then returns the first whitespace-separated field; empty input returns `""`.
  - `func Load(root string, after time.Time) ([]Call, error)`: streams every `<root>/*/*.jsonl`, pairs `tool_use` blocks with `tool_result` blocks by id, and returns calls with `Time >= after`. A missing root returns `nil, nil`. Skips: `AskUserQuestion`, results whose `permissionDecision.decision` is set and not `accept`, unpaired calls, rows without a timestamp, negative durations, malformed lines.

- [ ] **Step 1: Confirm the prompted value on real logs.** In the scratchpad, run a throwaway script over `~/.claude/projects/*/*.jsonl` that prints only aggregate counts of distinct `(decision, source)` pairs, no content. Record the pairs in `docs/superpowers/specs/2026-11-29-lag-claude-design.md` under "Waiting on you", replacing "Unconfirmed". If no non-`config` source exists, keep the README caveat from the spec and note it in `NOTES.md`.
- [ ] **Step 2: Write the failing tests** in `claudelog_test.go`, building fixtures with a helper that writes JSON Lines into `t.TempDir()/proj/s.jsonl`:
  - `TestLoadPairsByIDAndComputesDuration` (use at 12:00:00, result at 12:00:04.5 gives `DurMs == 4500`, `Tool == "Bash"`, `Cmd == "go"`).
  - `TestLoadParallelCallsGetOwnDurations` (two `tool_use` blocks in one row, results at +1 s and +6 s give 1000 and 6000).
  - `TestLoadSkipsUnpairedMissingTimestampMalformedAndNegative` (four bad inputs plus one good call yield exactly 1 call).
  - `TestLoadExcludesAskUserQuestion`.
  - `TestLoadExcludesRejectedAndMarksPrompted` (`decision: "reject"` is dropped; `source: "user"` sets `Prompted`; `source: "config"` does not).
  - `TestLoadFiltersByCallTimeNotFileTime` (call at 2026-01-01 with `after` 2026-11-01 is dropped).
  - `TestLoadSurvivesVeryLongLine` (1.1 MB line between two valid calls yields 2 calls).
  - `TestLoadMissingRootReturnsNil`.
  - `TestCallDoesNotRetainArguments` (command `go test --secret-arg-xyz`; `fmt.Sprintf("%+v", call)` doesn't contain `secret-arg-xyz`).
  - `TestFirstWord` (table: `go test ./...`→`go`; `cd C:\p && go test`→`go`; `Set-Location x; go build`→`go`; `FOO=1 make`→`make`; `""`→`""`).
- [ ] **Step 3: Run** `go test ./internal/claudelog/`. Expected: FAIL, package has no code.
- [ ] **Step 4: Implement** the interfaces above. Read lines with `bufio.Reader.ReadBytes('\n')`, decode each into a small struct holding only the fields in Global Constraints, and keep a per-file map from tool-use id to `{time, tool, cmd}`.
- [ ] **Step 5: Run** `go test ./internal/claudelog/`. Expected: PASS.
- [ ] **Step 6: Commit** `git add . && git commit -m "feat: read Claude Code logs"`.

### Task 2: Grouping and report options

**Files:**
- Create: `internal/claudelog/group.go`
- Modify: `internal/report/report.go`
- Test: `internal/claudelog/group_test.go`, `internal/report/report_test.go`

**Interfaces:**
- Consumes: `claudelog.Call` (Task 1), `store.Record`, `report.Build` (existing).
- Produces:
  - `func Group(calls []Call, by string) (recs []store.Record, prompted map[string]int)`: `by` is `"tool"` or `"cmd"`. Key is `Tool` for `"tool"`; for `"cmd"`, `Tool + " " + Cmd` when `Cmd != ""`, else `Tool`. Non-prompted calls become `store.Record{Time, Tag: key, Cmd: []string{key}, WallMs: DurMs}`; prompted calls only increment `prompted[key]`.
  - `type report.Options struct { HideWait bool; Prompted map[string]int }`.
  - `func report.WriteTextOpts(w io.Writer, rows []Row, o Options)` and `func report.WriteJSONOpts(w io.Writer, rows []Row, o Options) error`. `WriteText` and `WriteJSON` call them with zero `Options`, so existing output is unchanged. With `HideWait`, the WAIT column and `wait_share` field are omitted. With a non-nil `Prompted`, a `PROMPTED` column and `prompted` field appear. A key with prompted calls but no timed calls still gets a row (`RUNS` 0, `p50 n/a`).

- [ ] **Step 1: Write the failing tests.** `TestGroupByTool` and `TestGroupByCmd` (`Bash go` and `Bash git` split; `Edit` stays `Edit`), `TestGroupCountsPromptedSeparately`. In `report_test.go`: `TestWriteTextHideWaitOmitsColumn` (no `WAIT` in output), `TestWriteTextShowsPromptedColumn`, `TestWriteJSONOptsOmitsWaitShare`, and `TestWriteTextUnchangedWithZeroOptions` (output equals today's `WriteText` for a fixed fixture).
- [ ] **Step 2: Run** `go test ./internal/...`. Expected: FAIL on undefined symbols.
- [ ] **Step 3: Implement** the interfaces above. Keep `Row` unchanged; build the prompted-only rows inside `WriteTextOpts` and `WriteJSONOpts`.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS, including every earlier report test.
- [ ] **Step 5: Commit** `git commit -am "feat: group Claude calls, report options"`.

### Task 3: Command, README, real run

**Files:**
- Modify: `main.go`, `README.md`, `NOTES.md`
- Test: `main_test.go`

**Interfaces:**
- Consumes: `claudelog.Load`, `claudelog.Group`, `claudelog.DefaultRoot`, `report.ParseSince`, `report.Build`, `report.WriteTextOpts`, `report.WriteJSONOpts`.
- Produces: `lag claude [--since 7d] [--by tool|cmd] [--dir PATH] [--json]`. Add it to the usage string. Invalid `--by` prints an error and exits 2.

- [ ] **Step 1: Write the failing tests** in `main_test.go`: `TestClaudeCmdEmptyDirPrintsNotFound` (output contains `no Claude Code logs found at`, exit 0), `TestClaudeCmdRejectsBadBy` (exit 2), and `TestClaudeCmdEndToEnd` (a synthetic log in a temp dir produces a `Bash` row; output has no `WAIT` and no argument text). Extract `claudeCmd(args []string, stdout io.Writer) int` so tests can capture output.
- [ ] **Step 2: Run** `go test .`. Expected: FAIL.
- [ ] **Step 3: Implement `claudeCmd`.** Load with `after = now - 2*window` so the previous window is available, group, `report.Build` with the same window, then print through the Opts writers with `HideWait: true`.
- [ ] **Step 4: Run** `go vet ./... && go test ./...`. Expected: all PASS. Also cross-build: `GOOS=linux go build ./...` exits 0.
- [ ] **Step 5: Real run.** Run `lag claude --since 30d` and `lag claude --since 30d --by cmd` on this machine. Expected: a table with `Bash` and `PowerShell` rows and no WAIT column. Check the output holds no command arguments or file content. Paste the aggregate tables, not raw lines, into the README as sample output.
- [ ] **Step 6: Update `README.md`** (usage, sample output, the prompted-calls rule, the privacy rule, "log format is undocumented and may change") and add a `NOTES.md` entry `[deferred] Claude Code hooks as a fallback if the log format changes`.
- [ ] **Step 7: Commit** `git add . && git commit -m "feat: add lag claude"`. Don't push; the user decides when.
