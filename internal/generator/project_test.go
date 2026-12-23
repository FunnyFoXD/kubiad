package generator

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FunnyFoXD/kubiad/internal/parser"
)

func TestSourceProjectsMatchGoldens(t *testing.T) {
	for _, golden := range operatorGoldens() {
		t.Run(golden.name, func(t *testing.T) {
			source := filepath.Join("..", "..", "examples", golden.directory+".kbi")
			program, err := parser.ParseFile(source)
			if err != nil {
				t.Fatal(err)
			}
			// Generation must work without the Go toolchain on PATH
			t.Setenv("PATH", t.TempDir())
			destination := t.TempDir()
			if err := Generate(program, destination, Options{Module: golden.module}); err != nil {
				t.Fatal(err)
			}
			compareTrees(t, goldenDirectory(t, golden.directory), destination)
		})
	}
}

func TestWriteProjectValidatesGoBeforeWriting(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "project")
	err := writeProject(destination, map[string]string{
		"config.yaml": "kind: Deployment",
		"main.go":     "package main\nfunc main(",
	})
	if err == nil || !strings.Contains(err.Error(), "format main.go") {
		t.Fatalf("expected a formatting error for main.go, got %v", err)
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no project on formatting failure, got %v", err)
	}
}
