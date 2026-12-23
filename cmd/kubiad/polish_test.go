package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIUsageAndOutputSafety(t *testing.T) {
	source := filepath.Join("..", "..", "examples", "worker-application.kbi")
	root := t.TempDir()
	output := filepath.Join(root, "operator")
	for _, test := range []struct {
		args    []string
		code    int
		message string
	}{
		{[]string{"--help"}, 0, "Commands:"},
		{[]string{"build", "--help"}, 0, "--output"},
		{[]string{"unknown"}, 2, "unknown command"},
		{[]string{"check", source, "extra"}, 2, "unexpected arguments"},
		{[]string{"build", source}, 2, "--output is required"},
		{[]string{"build", source, "--output", output, "extra"}, 2, "unexpected argument"},
		{[]string{"build", source, "--output", output, "--module", "bad module"}, 1, "invalid Go module path"},
		{[]string{"check", filepath.Join(root, "missing.kbi")}, 1, "error[input]"},
	} {
		var stdout, stderr bytes.Buffer
		if got := run(test.args, &stdout, &stderr); got != test.code || !strings.Contains(stdout.String()+stderr.String(), test.message) {
			t.Fatalf("%v: code=%d stdout=%q stderr=%q", test.args, got, stdout.String(), stderr.String())
		}
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("invalid arguments created output: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if got := run([]string{"build", source, "--output", output}, &stdout, &stderr); got != 0 || !strings.Contains(stdout.String(), "Generated WorkerApplication") {
		t.Fatalf("build failed: %d %s", got, stderr.String())
	}
	marker := filepath.Join(output, "go.mod")
	before, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if got := run([]string{"build", source, "--output", output, "--module", "example.test/other"}, &stdout, &stderr); got != 1 || !strings.Contains(stderr.String(), "not empty") || stdout.Len() != 0 {
		t.Fatalf("overwrite not rejected: %d %s", got, stderr.String())
	}
	after, err := os.ReadFile(marker)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("existing project was changed")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(output, link); err == nil {
		stderr.Reset()
		if got := run([]string{"build", source, "--output", link}, &stdout, &stderr); got != 1 || !strings.Contains(stderr.String(), "symbolic link") {
			t.Fatalf("symbolic link accepted: %d %s", got, stderr.String())
		}
	}
}
