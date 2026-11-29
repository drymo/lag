// Package runner runs a command and measures how long it takes.
package runner

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/drymo/lag/internal/store"
)

// ErrNotFound means the program to run doesn't exist.
var ErrNotFound = errors.New("command not found")

// Run executes args[0] with args[1:], streams stdin, stdout, and stderr,
// and returns a record with wall, user, and system time. A non-zero exit is
// reported in Record.Exit, not as an error.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) (store.Record, error) {
	if len(args) == 0 {
		return store.Record{}, errors.New("no command given")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr

	start := time.Now()
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return store.Record{}, fmt.Errorf("%w: %s", ErrNotFound, args[0])
		}
		return store.Record{}, err
	}
	err := cmd.Wait()
	wall := time.Since(start)

	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return store.Record{}, err
	}
	ps := cmd.ProcessState
	return store.Record{
		Time:   start.UTC(),
		Cmd:    append([]string(nil), args...),
		Exit:   exitCode(ps),
		WallMs: ms(wall),
		UserMs: ms(ps.UserTime()),
		SysMs:  ms(ps.SystemTime()),
	}, nil
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// exitCode returns the process exit code, or 128+N when signal N killed it.
func exitCode(ps *os.ProcessState) int {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ps.ExitCode()
}
