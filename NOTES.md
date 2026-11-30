# Dead ends

Things tried or dropped, with the reason. Labels: `[abandoned]`, `[not useful]`, `[deferred]`.

- `[deferred]` Phase attribution (boot, require, test): version 2. Version 1 records wall, user, and system time only.
- `[not useful]` Running `lag` from Git Bash on Windows: Git Bash hands native programs a `PATH` that hides `go`, so `lag run -- go version` reports "command not found". PowerShell and WSL work.
- `[not useful]` Trusting WAIT on Windows: CPU time covers only the direct child, so wrappers and build tools that spawn processes read about 100% wait. Fixing it needs a Windows job object, which means leaving the standard library. Documented in the README instead.
- `[deferred]` Claude Code hooks (`PreToolUse`, `PostToolUse`) as a fallback if the log format changes. Needs a stable pairing id in the hook payload, which is unverified.
- `[not useful]` Perfect first-word parsing for `--by cmd`: shell keywords (`for`, `until`) and variables (`$o`) still appear as keys. Parsing shell properly needs more than the standard library.
