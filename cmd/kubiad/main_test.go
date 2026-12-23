package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGenerateOperatorCommands(t *testing.T) {
	for _, test := range []struct {
		name    string
		command string
		module  string
	}{
		{name: "WebApplication", command: "generate-web-application", module: "example.test/webapplication"},
		{name: "WorkerApplication", command: "generate-worker-application", module: "example.test/workerapplication"},
		{name: "ScalableWebApplication", command: "generate-scalable-web-application", module: "example.test/scalablewebapplication"},
	} {
		t.Run(test.name, func(t *testing.T) {
			destination := t.TempDir()
			command := exec.Command("go", "run", ".", test.command, "--output", destination, "--module", test.module)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("run CLI: %v\n%s", err, output)
			}
			build := exec.Command("go", "build", "-mod=readonly", "./...")
			build.Dir = destination
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build generated project: %v\n%s", err, output)
			}
		})
	}
}

func TestSourceCommands(t *testing.T) {
	source, err := filepath.Abs(filepath.Join("..", "..", "examples", "web-application.kbi"))
	if err != nil {
		t.Fatal(err)
	}
	check := exec.Command("go", "run", ".", "check", source)
	if output, err := check.CombinedOutput(); err != nil {
		t.Fatalf("check source: %v\n%s", err, output)
	}
	destination := t.TempDir()
	build := exec.Command("go", "run", ".", "build", source, "--output", destination, "--module", "example.test/from-source")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build source: %v\n%s", err, output)
	}
	generated := exec.Command("go", "build", "-mod=readonly", "./...")
	generated.Dir = destination
	if output, err := generated.CombinedOutput(); err != nil {
		t.Fatalf("build generated source operator: %v\n%s", err, output)
	}
}
