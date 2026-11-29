// Command lag times any command and reports how long you wait.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/drymo/lag/internal/runner"
	"github.com/drymo/lag/internal/store"
)

const usage = `usage:
  lag run [-t TAG] -- CMD [ARGS...]   run CMD and record its timing
  lag report [--since 7d] [--json]    show p50 and p95 per tag or command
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

func runCmd(args []string) int {
	tag, cmd, err := parseRunArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lag: %v\n%s", err, usage)
		return 2
	}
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
