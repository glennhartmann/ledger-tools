package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"one", "two"}} {
		var stderr bytes.Buffer
		if code := run(args, &stderr); code != 1 || !strings.Contains(stderr.String(), "transactionsorter <file>") {
			t.Errorf("run(%q) returned %d with stderr %q", args, code, stderr.String())
		}
	}
}

func TestInvalidTransaction(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"2026/01/01", "line 1: expected a space or tab"},
		{"; comment\n\n2026/02/30 Private purchase\n", "line 3: invalid transaction date"},
	} {
		path := filepath.Join(t.TempDir(), "test.ledger")
		if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		if code := run([]string{path}, &stderr); code != 1 {
			t.Errorf("got exit code %d, want 1", code)
		}
		msg := stderr.String()
		if !strings.Contains(msg, path+": "+tc.want) || !strings.Contains(msg, "YYYY/MM/DD") {
			t.Errorf("expected file, line and date format in %q", msg)
		}
		if strings.Contains(msg, "Private purchase") {
			t.Errorf("unexpected transaction description in %q", msg)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != tc.input {
			t.Errorf("expected unchanged input, got %q, %v", got, err)
		}
	}
}
