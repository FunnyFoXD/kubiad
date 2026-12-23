package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	if got := kubiadVersion(); got == "" || got == "(devel)" {
		t.Fatalf("invalid build version %q", got)
	}
	saved := version
	t.Cleanup(func() { version = saved })
	version = "v0.1.0-rc.1"
	for _, test := range []struct {
		args           []string
		status         int
		stdout, stderr string
	}{
		{[]string{"version"}, 0, "kubiad v0.1.0-rc.1\n", ""},
		{[]string{"--version"}, 0, "kubiad v0.1.0-rc.1\n", ""},
		{[]string{"version", "--help"}, 0, "Usage: kubiad version\n", ""},
		{[]string{"version", "extra"}, 2, "", "error: unexpected arguments\nUsage: kubiad version\n"},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(test.args, &stdout, &stderr)
			if status != test.status || stdout.String() != test.stdout || stderr.String() != test.stderr {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}
