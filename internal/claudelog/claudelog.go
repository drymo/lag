// Package claudelog reads Claude Code session logs and returns timed tool
// calls. It keeps only timestamps, tool names, and the first word of a
// command; it never retains prompts, arguments, or output.
package claudelog

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Call is one completed tool call.
type Call struct {
	Time     time.Time // timestamp of the tool_use row
	Tool     string
	Cmd      string // first word of input.command, empty for other tools
	DurMs    float64
	Prompted bool // a person approved it by hand
}

// DefaultRoot returns the Claude Code log root, <home>/.claude/projects.
func DefaultRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".claude", "projects")
	}
	return filepath.Join(home, ".claude", "projects")
}

// FirstWord returns the command name, skipping a leading directory change
// and environment assignments.
func FirstWord(command string) string {
	f := strings.Fields(command)
	for len(f) > 0 && (f[0] == "cd" || f[0] == "Set-Location") {
		rest := -1
		for j := 1; j < len(f); j++ {
			if f[j] == "&&" || f[j] == ";" || strings.HasSuffix(f[j], ";") {
				rest = j + 1
				break
			}
		}
		if rest < 0 {
			return f[0]
		}
		f = f[rest:]
	}
	for len(f) > 1 && isAssignment(f[0]) {
		f = f[1:]
	}
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

func isAssignment(s string) bool {
	i := strings.IndexByte(s, '=')
	if i <= 0 {
		return false
	}
	for _, r := range s[:i] {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

type row struct {
	Type       string    `json:"type"`
	Timestamp  time.Time `json:"timestamp"`
	Permission *struct {
		Decision string `json:"decision"`
		Source   string `json:"source"`
	} `json:"permissionDecision"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type contentBlock struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ToolUseID string `json:"tool_use_id"`
	Input     struct {
		Command string `json:"command"`
	} `json:"input"`
}

type pending struct {
	time time.Time
	tool string
	cmd  string
}

// Load reads every <root>/*/*.jsonl and returns calls with Time >= after.
// A missing root returns nil, nil.
func Load(root string, after time.Time) ([]Call, error) {
	files, err := filepath.Glob(filepath.Join(root, "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	var out []Call
	for _, f := range files {
		calls, err := loadFile(f, after)
		if err != nil {
			continue // unreadable file: skip, don't fail the report
		}
		out = append(out, calls...)
	}
	return out, nil
}

func loadFile(path string, after time.Time) ([]Call, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	r := bufio.NewReader(fh)
	open := map[string]pending{}
	var out []Call
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			handle(line, open, after, &out)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return out, err
		}
	}
}

func handle(line []byte, open map[string]pending, after time.Time, out *[]Call) {
	if len(line) < 2 || line[0] != '{' {
		return
	}
	var rw row
	if json.Unmarshal(line, &rw) != nil || rw.Timestamp.IsZero() {
		return
	}
	if rw.Type != "assistant" && rw.Type != "user" {
		return
	}
	var blocks []contentBlock
	if json.Unmarshal(rw.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		switch b.Type {
		case "tool_use":
			if b.ID == "" || b.Name == "AskUserQuestion" {
				continue
			}
			p := pending{time: rw.Timestamp, tool: b.Name}
			if b.Input.Command != "" {
				p.cmd = FirstWord(b.Input.Command)
			}
			open[b.ID] = p
		case "tool_result":
			p, ok := open[b.ToolUseID]
			if !ok {
				continue
			}
			delete(open, b.ToolUseID)
			if rw.Permission != nil && rw.Permission.Decision != "" && rw.Permission.Decision != "accept" {
				continue
			}
			dur := rw.Timestamp.Sub(p.time)
			if dur < 0 || p.time.Before(after) {
				continue
			}
			prompted := rw.Permission != nil && rw.Permission.Source != "" && rw.Permission.Source != "config"
			*out = append(*out, Call{
				Time: p.time, Tool: p.tool, Cmd: p.cmd,
				DurMs: float64(dur) / float64(time.Millisecond), Prompted: prompted,
			})
		}
	}
}
