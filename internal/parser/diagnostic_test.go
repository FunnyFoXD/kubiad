package parser

import (
	"errors"
	"strings"
	"testing"

	"github.com/FunnyFoXD/kubiad/internal/ir"
)

func TestFormatDiagnosticSourceContext(t *testing.T) {
	for _, test := range []struct {
		name, source string
		span         ir.SourceSpan
		excerpt      string
	}{
		{"tabs and Unicode", "\té...\r\n", ir.SourceSpan{File: "test.kbi", StartLine: 1, StartColumn: 3, EndLine: 1, EndColumn: 6}, "1 |     é...\n  |      ^^^"},
		{"EOF", "operator A {\n", ir.SourceSpan{File: "test.kbi", StartLine: 2, StartColumn: 1, EndLine: 2, EndColumn: 1}, "2 | \n  | ^"},
		{"multiline", " abc\n def", ir.SourceSpan{File: "test.kbi", StartLine: 1, StartColumn: 2, EndLine: 2, EndColumn: 3}, "1 |  abc\n  |  ^^^"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := &Diagnostic{Span: test.span, Phase: SyntaxPhase, Message: "example error", Hint: "example hint"}
			output := FormatDiagnostic(err, []byte(test.source))
			for _, want := range []string{"error[syntax]: example error", test.excerpt, "help: example hint"} {
				if !strings.Contains(output, want) {
					t.Fatalf("missing %q in\n%s", want, output)
				}
			}
		})
	}
	if got := FormatDiagnostic(errors.New("read failed"), nil); got != "error: read failed" {
		t.Fatal(got)
	}
}
