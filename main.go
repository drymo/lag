// Command lag times any command and reports how long you wait.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/drymo/lag/internal/claudelog"
	"github.com/drymo/lag/internal/report"
	"github.com/drymo/lag/internal/runner"
	"github.com/drymo/lag/internal/store"
)

const usage = `usage:
  lag run [-t TAG] -- CMD [ARGS...]   run CMD and record its timing
  lag report [--since 7d] [--json]    show p50 and p95 per tag or command
  lag claude [--since 7d] [--by tool|cmd] [--dir PATH] [--json]
                                      show p50 and p95 of Claude Code tool calls
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return runCmd(args[1:])
	case "claude":
		return claudeCmd(args[1:], os.Stdout)
	case "report":
		return reportCmd(args[1:])
	default:
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
}

// parseRunArgs splits `[-t TAG] -- CMD ARGS...`. Everything after the first
// `--` belongs to the wrapped command.
func parseRunArgs(args []string) (tag string, cmd []string, err error) {
	i := 0
	for ; i < len(args); i++ {
		switch args[i] {
		case "--":
			cmd = args[i+1:]
			if len(cmd) == 0 {
				return "", nil, errors.New("missing command after --")
			}
			return tag, cmd, nil
		case "-t":
			if i+1 >= len(args) {
				return "", nil, errors.New("-t needs a value")
			}
			tag = args[i+1]
			i++
		default:
			return "", nil, fmt.Errorf("unexpected argument %q (put the command after --)", args[i])
		}
	}
	return "", nil, errors.New("missing -- before the command")
}

func reportCmd(args []string) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	since := fs.String("since", "7d", "window, such as 7d, 36h, or 90m")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	window, err := report.ParseSince(*since)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n", err)
		return 2
	}
	recs, err := store.Load(store.Path())
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n", err)
		return 1
	}
	rows := report.Build(recs, time.Now(), window)
	if *asJSON {
		if err := report.WriteJSON(os.Stdout, rows); err != nil {
			fmt.Fprintf(os.Stderr, "lag: %v\n", err)
			return 1
		}
		return 0
	}
	report.WriteText(os.Stdout, rows)
	return 0
}

func runCmd(args []string) int {
	tag, cmd, err := parseRunArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n%s", err, usage)
		return 2
	}
	// Ctrl-C reaches the child too. Swallow it here so lag waits for the
	// child, records the run, and exits with the child's code.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)
	go func() {
		for range sigs {
		}
	}()

	rec, err := runner.Run(cmd, os.Stdin, os.Stdout, os.Stderr)
	if errors.Is(err, runner.ErrNotFound) {
		fmt.Fprintf(os.Stderr, "lag: %v\n", err)
		return 127
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n", err)
		return 1
	}
	rec.Tag = tag
	if err := store.Append(store.Path(), rec); err != nil {
		fmt.Fprintf(os.Stderr, "lag: could not record run: %v\n", err)
	}
	if rec.Exit < 0 {
		return 1
	}
	return rec.Exit
}

// claudeCmd reports tool-call latency from Claude Code session logs.
func claudeCmd(args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("claude", flag.ContinueOnError)
	since := fs.String("since", "7d", "window, such as 7d, 36h, or 90m")
	by := fs.String("by", "tool", "group by tool or cmd")
	dir := fs.String("dir", claudelog.DefaultRoot(), "Claude Code log root")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *by != "tool" && *by != "cmd" {
		fmt.Fprintf(os.Stderr, "lag: --by must be tool or cmd, got %q\n", *by)
		return 2
	}
	window, err := report.ParseSince(*since)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n", err)
		return 2
	}
	now := time.Now()
	calls, err := claudelog.Load(*dir, now.Add(-2*window))
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n", err)
		return 1
	}
	if files, _ := filepath.Glob(filepath.Join(*dir, "*", "*.jsonl")); len(files) == 0 {
		fmt.Fprintf(stdout, "no Claude Code logs found at %s\n", *dir)
		return 0
	}
	recs, prompted := claudelog.Group(calls, *by)
	rows := report.Build(recs, now, window)
	opts := report.Options{HideWait: true, Prompted: prompted}
	if *asJSON {
		if err := report.WriteJSONOpts(stdout, rows, opts); err != nil {
			fmt.Fprintf(os.Stderr, "lag: %v\n", err)
			return 1
		}
		return 0
	}
	report.WriteTextOpts(stdout, rows, opts)
	return 0
}
