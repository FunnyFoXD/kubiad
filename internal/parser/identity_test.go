package parser

import (
	"fmt"
	"strings"
	"testing"
)

func TestAPIIdentityDiagnostics(t *testing.T) {
	for _, test := range []struct {
		kind, group, version, badField string
	}{
		{"TestApp", "apps.example.test", "v2beta1", ""},
		{"TestApp", "local", "v1", "group"},
		{"TestApp", "bad..test", "v1", "group"},
		{"TestApp", "Apps.example.test", "v1", "group"},
		{"TestApp", "apps.example.test", "v1.0", "version"},
		{"TestApp", "apps.example.test", "2beta1", "version"},
		{"Test_App", "apps.example.test", "v1", "kind"},
		{strings.Repeat("X", 60), "apps.example.test", "v1", "kind"},
	} {
		source := fmt.Sprintf(`operator %s {
    api {
        group = %q
        version = %q
        kind = %q
    }
    spec {}
    resources { deployment app { image = "worker" replicas = 1 } }
}`, test.kind, test.group, test.version, test.kind)
		_, err := Parse("identity.kbi", []byte(source))
		if test.badField == "" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		line := map[string]int{"group": 3, "version": 4, "kind": 5}[test.badField]
		d, ok := err.(*Diagnostic)
		if !ok || d.Phase != SemanticPhase || d.Span.StartLine != line || !strings.Contains(d.Message, "api."+test.badField) {
			t.Errorf("%+v: want semantic error for %s on line %d, got %v", test, test.badField, line, err)
		}
	}
}
