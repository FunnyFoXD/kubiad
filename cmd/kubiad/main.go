package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/FunnyFoXD/kubiad/internal/generator"
	"github.com/FunnyFoXD/kubiad/internal/ir"
	"github.com/FunnyFoXD/kubiad/internal/parser"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `Usage: kubiad <command> [options]

Commands:
  version, --version                 Print the Kubiad version
  check <source.kbi>                 Validate source and IR
  build <source.kbi> --output <dir> Generate a standalone operator
  generate-web-application          Generate the reference web operator
  generate-worker-application       Generate the reference worker operator
  generate-scalable-web-application Generate the reference scalable operator

Generation options: --output <new or empty directory> [--module <path>]
Run kubiad <command> --help for command usage.`

func run(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	command, args := arguments[0], arguments[1:]
	if command == "help" || command == "--help" || command == "-h" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if command == "version" || command == "--version" {
		if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
			fmt.Fprintln(stdout, "Usage: kubiad version")
			return 0
		}
		if len(args) != 0 {
			fmt.Fprintln(stderr, "error: unexpected arguments\nUsage: kubiad version")
			return 2
		}
		fmt.Fprintln(stdout, "kubiad", kubiadVersion())
		return 0
	}
	program, reference := programForCommand(command)
	if command != "check" && command != "build" && !reference {
		fmt.Fprintf(stderr, "error: unknown command %q\n%s\n", command, usage)
		return 2
	}
	commandUsage := "Usage: kubiad " + command
	if !reference {
		commandUsage += " <source.kbi>"
	}
	if command != "check" {
		commandUsage += " --output <directory> [--module <module-path>]"
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, commandUsage)
		return 0
	}
	var source string
	if !reference {
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			fmt.Fprintln(stderr, "error: source file is required\n"+commandUsage)
			return 2
		}
		source, args = args[0], args[1:]
	}
	if command == "check" {
		if len(args) != 0 {
			fmt.Fprintln(stderr, "error: unexpected arguments\n"+commandUsage)
			return 2
		}
	} else {
		flags := flag.NewFlagSet(command, flag.ContinueOnError)
		flags.SetOutput(stderr)
		flags.Usage = func() { fmt.Fprintln(stderr, commandUsage) }
		output := flags.String("output", "", "Generated project directory")
		module := flags.String("module", "", "Generated Go module path")
		if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
			return 0
		} else if err != nil {
			return 2
		}
		if flags.NArg() != 0 {
			fmt.Fprintf(stderr, "error: unexpected argument %q\n%s\n", flags.Arg(0), commandUsage)
			return 2
		}
		if strings.TrimSpace(*output) == "" {
			fmt.Fprintln(stderr, "error: --output is required\n"+commandUsage)
			return 2
		}
		if !reference {
			var ok bool
			program, ok = parseSource(source, stderr)
			if !ok {
				return 1
			}
		}
		if err := generator.Generate(program, *output, generator.Options{Module: *module}); err != nil {
			fmt.Fprintln(stderr, "error[generation]:", err)
			return 1
		}
		fmt.Fprintf(stdout, "Generated %s in %s\n", program.API.Kind, *output)
		return 0
	}
	if _, ok := parseSource(source, stderr); !ok {
		return 1
	}
	fmt.Fprintf(stdout, "%s: valid\n", source)
	return 0
}

func parseSource(path string, stderr io.Writer) (ir.Program, bool) {
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(stderr, "error[input]:", err)
		return ir.Program{}, false
	}
	program, err := parser.Parse(path, source)
	if err != nil {
		fmt.Fprintln(stderr, parser.FormatDiagnostic(err, source))
		return ir.Program{}, false
	}
	return program, true
}

func programForCommand(command string) (ir.Program, bool) {
	switch command {
	case "generate-web-application":
		return ir.WebApplication(), true
	case "generate-worker-application":
		return ir.WorkerApplication(), true
	case "generate-scalable-web-application":
		return ir.ScalableWebApplication(), true
	default:
		return ir.Program{}, false
	}
}
