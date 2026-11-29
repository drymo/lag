package main

import (
	"reflect"
	"testing"
)

func TestFlagsAfterDoubleDashBelongToCommand(t *testing.T) {
	tag, cmd, err := parseRunArgs([]string{"--", "ls", "-t", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "" || !reflect.DeepEqual(cmd, []string{"ls", "-t", "x"}) {
		t.Fatalf("got tag %q cmd %v", tag, cmd)
	}
}

func TestParseRunArgsTag(t *testing.T) {
	tag, cmd, err := parseRunArgs([]string{"-t", "build", "--", "go", "build"})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "build" || !reflect.DeepEqual(cmd, []string{"go", "build"}) {
		t.Fatalf("got tag %q cmd %v", tag, cmd)
	}
}

func TestParseRunArgsRequiresCommand(t *testing.T) {
	if _, _, err := parseRunArgs([]string{"-t", "x", "--"}); err == nil {
		t.Fatal("want error for empty command")
	}
	if _, _, err := parseRunArgs([]string{"-t", "x"}); err == nil {
		t.Fatal("want error for missing --")
	}
}
