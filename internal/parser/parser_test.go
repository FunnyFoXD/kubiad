package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FunnyFoXD/kubiad/internal/ir"
)

func TestParseReferenceProgram(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "examples", "web-application.kbi"))
	if err != nil {
		t.Fatal(err)
	}
	program, err := Parse("examples/web-application.kbi", source)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if err := program.Validate(); err != nil {
		t.Fatalf("Program.Validate() error = %v", err)
	}
	if program.Operator.Name != "WebApplication" || program.API.Group != "apps.kubiad.dev" {
		t.Fatalf("program identity = %#v", program)
	}
	if len(program.SpecFields) != 3 || len(program.StatusFields) != 2 || len(program.Deployments) != 1 || len(program.Services) != 1 {
		t.Fatalf("program shape = %#v", program)
	}
	if program.Deployments[0].Image.Kind != ir.SpecFieldReferenceExpression || program.Services[0].TargetDeploymentID != "deployment:application" {
		t.Fatalf("resource references were not lowered correctly: %#v", program)
	}
}

func TestParseSupportsCommentsEscapesAndBoolLiterals(t *testing.T) {
	program, err := Parse("bool.kbi", []byte(`/* heading */
operator BoolStatus {
  api { group = "apps.kubiad.dev" version = "v1alpha1" kind = "BoolStatus" }
  spec { enabled: bool { default = true } image: string { default = "nginx:\"latest" } replicas: int { default = 1 } }
  status { ready: bool }
  resources { deployment application { image = spec.image replicas = spec.replicas } }
  reconcile { otherwise { status.ready = false } }
}`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got := program.SpecFields[0].Default.Bool; !got {
		t.Fatalf("bool default = %t, want true", got)
	}
	if got := program.Reconcile.Otherwise.Assignments[0].Value; got.Kind != ir.BoolConstantExpression || got.BoolValue {
		t.Fatalf("bool status literal = %#v, want false", got)
	}
}

func TestParseReportsSourceDiagnostics(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		contains string
	}{
		{
			name:     "missing closing brace",
			source:   `operator Broken { api { group = "apps.example.test" version = "v1" kind = "Broken" } spec {} resources {}`,
			contains: "broken.kbi:1:",
		},
		{
			name:     "unknown spec field",
			source:   `operator Broken { api { group = "apps.example.test" version = "v1" kind = "Broken" } spec { image: string { required } replicas: int { default = 1 } } resources { deployment app { image = spec.unknown replicas = spec.replicas } } }`,
			contains: "unknown spec field \"unknown\"",
		},
		{
			name:     "observed value in desired state",
			source:   `operator Broken { api { group = "apps.example.test" version = "v1" kind = "Broken" } spec { image: string { required } replicas: int { default = 1 } } resources { deployment app { image = spec.image replicas = deployment.app.readyReplicas } } }`,
			contains: "observed value cannot define desired state",
		},
		{
			name:     "incomplete status path",
			source:   `operator Broken { api { group = "apps.example.test" version = "v1" kind = "Broken" } spec { image: string { required } replicas: int { default = 1 } } status { phase: string } resources { deployment app { image = spec.image replicas = spec.replicas } } reconcile { when deployment.app.ready { status.phase = "Ready" } } }`,
			contains: "requires otherwise",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Parse("broken.kbi", []byte(test.source))
			if err == nil || !strings.Contains(err.Error(), test.contains) {
				t.Fatalf("Parse() error = %v, want message containing %q", err, test.contains)
			}
		})
	}
}

func TestParseRejectsQuotedKeywords(t *testing.T) {
	const source = `operator Example {
    api { group = "apps.example.test" version = "v1" kind = "Example" }
    spec { image: string { default = "when" } }
    status { phase: string }
    resources { deployment app { image = spec.image replicas = 1 } }
    reconcile {
        when deployment.app.ready { status.phase = "spec" }
        otherwise { status.phase = "otherwise" }
    }
}`
	if _, err := Parse("example.kbi", []byte(source)); err != nil {
		t.Fatalf("keywords in string values must remain legal: %v", err)
	}
	for _, word := range []string{"api", "spec", "status", "resources", "reconcile", "when", "otherwise"} {
		t.Run(word, func(t *testing.T) {
			prefix, suffix, found := strings.Cut(source, word+" ")
			if !found {
				t.Fatalf("missing keyword %q in test program", word)
			}
			broken := prefix + `"` + word + `" ` + suffix
			_, err := Parse("example.kbi", []byte(broken))
			diagnostic, ok := err.(*Diagnostic)
			if !ok || diagnostic.Phase != SyntaxPhase || diagnostic.Span.StartLine != strings.Count(prefix, "\n")+1 {
				t.Fatalf("expected a syntax error at quoted %q, got %v", word, err)
			}
		})
	}
}

func TestParseUTF8(t *testing.T) {
	const source = `operator Example {
    api { group = "apps.example.test" version = "v1" kind = "Example" }
    spec { image: string { default = "café" } }
    resources { deployment app { image = spec.image replicas = 1 } }
}`
	if _, err := Parse("example.kbi", []byte(source)); err != nil {
		t.Fatalf("valid UTF-8 string rejected: %v", err)
	}
	for _, test := range []struct {
		name, input, message string
		line, column         int
	}{
		{"unexpected rune", "// comment\n/*é*/Ж", "unexpected character 'Ж'", 2, 6},
		{"invalid byte in comment", "// �\xff\n" + source, "UTF-8", 1, 5},
		{"invalid byte in string", strings.Replace(source, "café", "café\xff", 1), "UTF-8", 3, 43},
		{"invalid byte after unquoting", strings.Replace(source, "café", `\xff`, 1), "UTF-8", 3, 38},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Parse("example.kbi", []byte(test.input))
			diagnostic, ok := err.(*Diagnostic)
			if !ok || diagnostic.Phase != LexicalPhase || !strings.Contains(diagnostic.Message, test.message) || diagnostic.Span.StartLine != test.line || diagnostic.Span.StartColumn != test.column {
				t.Fatalf("expected lexical error containing %q at %d:%d, got %v", test.message, test.line, test.column, err)
			}
		})
	}
}

func TestParseForwardDeploymentReference(t *testing.T) {
	const source = `operator Example {
    api { group = "apps.example.test" version = "v1" kind = "Example" }
    spec {}
    resources {
        service web { target = deployment.app port = 80 }
        deployment app { image = "nginx" replicas = 1 containerPort = 8080 }
    }
}`
	program, err := Parse("example.kbi", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if target := program.Services[0].TargetDeploymentID; target != program.Deployments[0].ID || program.Services[0].TargetPort.IntValue != 8080 {
		t.Fatalf("incorrect forward service target: %#v", program.Services[0])
	}
	observed := strings.Replace(source, "service web", `deployment other { image = "worker" replicas = deployment.app.readyReplicas }
        service web`, 1)
	if _, err := Parse("example.kbi", []byte(observed)); err == nil || !strings.Contains(err.Error(), "observed value cannot define desired state") {
		t.Fatalf("expected provenance error for forward reference, got %v", err)
	}
}
