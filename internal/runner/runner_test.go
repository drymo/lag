package runner

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// TestHelper is re-executed as the wrapped command. It does nothing unless
// LAG_HELPER is set.
func TestHelper(t *testing.T) {
	mode := os.Getenv("LAG_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "sleep":
		time.Sleep(50 * time.Millisecond)
	case "exit":
		n, _ := strconv.Atoi(os.Getenv("LAG_EXIT"))
		os.Exit(n)
	case "print":
		os.Stdout.WriteString("hi")
	}
	os.Exit(0)
}

func helper(t *testing.T, mode string) []string {
	t.Setenv("LAG_HELPER", mode)
	return []string{os.Args[0], "-test.run=^TestHelper$"}
}

func TestRunCapturesWallAndExitZero(t *testing.T) {
	rec, err := Run(helper(t, "sleep"), nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Exit != 0 || rec.WallMs < 50 {
		t.Fatalf("got exit %d wall %.1fms; want 0 and >= 50", rec.Exit, rec.WallMs)
	}
	if rec.Time.IsZero() || len(rec.Cmd) != 2 {
		t.Fatalf("record missing time or cmd: %+v", rec)
	}
}

func TestRunPassesThroughNonZeroExit(t *testing.T) {
	t.Setenv("LAG_EXIT", "3")
	rec, err := Run(helper(t, "exit"), nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("non-zero exit must not be an error, got %v", err)
	}
	if rec.Exit != 3 {
		t.Fatalf("got exit %d, want 3", rec.Exit)
	}
}

func TestRunStreamsStdout(t *testing.T) {
	var out bytes.Buffer
	if _, err := Run(helper(t, "print"), nil, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "hi" {
		t.Fatalf("got %q, want %q", got, "hi")
	}
}

func TestRunMissingProgram(t *testing.T) {
	_, err := Run([]string{"lag-no-such-program-xyz"}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestRunMissingPathIsNotFound(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-program")
	if runtime.GOOS == "windows" {
		missing += ".exe"
	}
	_, err := Run([]string{missing}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound for a path that doesn't exist", err)
	}
}

func TestRunSignalKilledChildExitsWith128PlusSignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no POSIX signals on Windows")
	}
	rec, err := Run([]string{"sh", "-c", "kill -9 $$"}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Exit != 137 {
		t.Fatalf("got exit %d, want 137", rec.Exit)
	}
}
