// Package parser turns Kubiad source text into validated intermediate representation
package parser

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/FunnyFoXD/kubiad/internal/ir"
)

// DiagnosticPhase identifies the frontend stage that rejected the source
type DiagnosticPhase string

const (
	LexicalPhase  DiagnosticPhase = "lexical"
	SyntaxPhase   DiagnosticPhase = "syntax"
	SemanticPhase DiagnosticPhase = "semantic"
)

// Diagnostic identifies a source location and explains a frontend error
type Diagnostic struct {
	Span    ir.SourceSpan
	Phase   DiagnosticPhase
	Message string
	Hint    string
}

func (d *Diagnostic) Error() string {
	if d.Span.File == "" {
		return d.Message
	}
	return fmt.Sprintf("%s:%d:%d: %s", d.Span.File, d.Span.StartLine, d.Span.StartColumn, d.Message)
}

func problem(span ir.SourceSpan, format string, arguments ...any) error {
	return &Diagnostic{Span: span, Message: fmt.Sprintf(format, arguments...)}
}

func problemWithHint(span ir.SourceSpan, hint, format string, arguments ...any) error {
	return &Diagnostic{Span: span, Message: fmt.Sprintf(format, arguments...), Hint: hint}
}

// FormatDiagnostic renders source context while preserving the structured diagnostic
func FormatDiagnostic(err error, source []byte) string {
	var diagnostic *Diagnostic
	if !errors.As(err, &diagnostic) {
		return "error: " + err.Error()
	}
	span := diagnostic.Span
	var output strings.Builder
	fmt.Fprintf(&output, "%s:%d:%d: error[%s]: %s", span.File, span.StartLine, span.StartColumn, diagnostic.Phase, diagnostic.Message)
	lines := strings.Split(string(source), "\n")
	if span.StartLine >= 1 && span.StartLine <= len(lines) && span.StartColumn >= 1 {
		line := []rune(strings.TrimSuffix(lines[span.StartLine-1], "\r"))
		start := min(span.StartColumn-1, len(line))
		end := len(line)
		if span.EndLine == span.StartLine {
			end = max(start, min(span.EndColumn-1, len(line)))
		}
		before := displaySource(line[:start])
		selected := displaySource(line[start:end])
		width := max(1, len([]rune(selected)))
		gutter := len(fmt.Sprint(span.StartLine))
		fmt.Fprintf(&output, "\n%*s |\n%d | %s\n%*s | %s%s", gutter, "", span.StartLine, displaySource(line), gutter, "", strings.Repeat(" ", len([]rune(before))), strings.Repeat("^", width))
	}
	if diagnostic.Hint != "" {
		fmt.Fprintf(&output, "\nhelp: %s", diagnostic.Hint)
	}
	return output.String()
}

func displaySource(line []rune) string {
	var output strings.Builder
	for _, character := range line {
		switch {
		case character == '\t':
			output.WriteString("    ")
		case unicode.IsControl(character):
			output.WriteRune('�')
		default:
			output.WriteRune(character)
		}
	}
	return output.String()
}

func inPhase(err error, phase DiagnosticPhase) error {
	var diagnostic *Diagnostic
	if errors.As(err, &diagnostic) {
		diagnostic.Phase = phase
	}
	return err
}
