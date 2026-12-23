package naming

import (
	"strings"
	"testing"
)

func TestKubernetesPart(t *testing.T) {
	for input, want := range map[string]string{
		"applicationService": "application-service", "API": "a-p-i",
		"web_api": "web-api", "web__Api_": "web-api", "WebApi": "web-api",
	} {
		if got := KubernetesPart(input); got != want {
			t.Errorf("%q became %q, want %q", input, got, want)
		}
	}
	prefix := strings.Repeat("a", 64)
	one, two := KubernetesPart(prefix+"b"), KubernetesPart(prefix+"c")
	if len(one) > 63 || len(two) > 63 || one == two {
		t.Errorf("resource names after shortening: %q, %q", one, two)
	}
}
