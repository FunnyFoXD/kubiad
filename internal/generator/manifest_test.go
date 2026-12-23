package generator

import (
	"strings"
	"testing"

	"github.com/FunnyFoXD/kubiad/internal/ir"
	"github.com/FunnyFoXD/kubiad/internal/parser"
)

func TestManifestFieldNamesAndDefaults(t *testing.T) {
	program, err := parser.Parse("example.kbi", []byte(`operator No {
        api { group = "1.2" version = "off" kind = "No" }
        spec {
            on: bool { required }
            message: string { default = "line\n\"quoted\"\\textλ" }
        }
        status { yes: bool }
        resources { deployment app { image = "nginx:1.27" replicas = 1 } }
        reconcile { otherwise { status.yes = spec.on } }
    }`))
	if err != nil {
		t.Fatal(err)
	}

	crd := renderCRD(program)
	for _, want := range []string{
		`group: "1.2"`, `- name: "off"`, `kind: "No"`, `singular: "no"`, `listKind: NoList`, `"on":`, `- "on"`,
		`"yes":`, `name: "Yes"`, `jsonPath: .status.yes`, `default: "line\n\"quoted\"\\text\u03bb"`,
	} {
		if !strings.Contains(crd, want) {
			t.Errorf("CRD is missing %q", want)
		}
	}
	if role := renderRBAC(program); !strings.Contains(role, `- "1.2"`) {
		t.Errorf("role loses the API group name:\n%s", role)
	}
	sample := renderSample(program)
	if !strings.Contains(sample, `kind: "No"`) || !strings.Contains(sample, `"on": true`) {
		t.Errorf("sample does not preserve string identifiers:\n%s", sample)
	}
}

func TestSampleRespectsFieldConstraints(t *testing.T) {
	program, err := parser.Parse("sample.kbi", []byte(`operator Sample {
        api { group = "apps.example.test" version = "v1" kind = "Sample" }
        spec {
            port: int { required range = 8080..8090 }
            count: int { required range = 0..0 }
            adjustment: int { required range = -10..-2 }
        }
        resources { deployment app { image = "nginx:1.27" replicas = spec.count containerPort = spec.port } }
    }`))
	if err != nil {
		t.Fatal(err)
	}
	sample := renderSample(program)
	for _, want := range []string{"port: 8080\n", "count: 0\n", "adjustment: -2\n"} {
		if !strings.Contains(sample, want) {
			t.Errorf("sample is missing %q:\n%s", want, sample)
		}
	}
}

func TestManifestWithoutStatus(t *testing.T) {
	program := optionalWorkerSpec()
	program.StatusFields = nil
	program.Reconcile = ir.Reconcile{}
	if sample := renderSample(program); !strings.Contains(sample, "spec: {}\n") {
		t.Errorf("empty sample spec must be an object:\n%s", sample)
	}
	if crd := renderCRD(program); strings.Contains(crd, "status:") || strings.Contains(crd, "additionalPrinterColumns:") {
		t.Error("CRD declares status for an operator without status fields")
	}
	if role := renderRBAC(program); strings.Contains(role, "/status") || !strings.Contains(role, "/finalizers") {
		t.Errorf("unexpected permissions for an operator without status fields:\n%s", role)
	}
}

func TestAPITypesPreserveLowercaseKind(t *testing.T) {
	for _, kind := range []string{"init", "int32"} {
		t.Run(kind, func(t *testing.T) {
			program := ir.WorkerApplication()
			program.API.Kind, program.Operator.Name = kind, kind
			program.API.Plural, program.Operator.Plural = kind+"s", kind+"s"
			destination := t.TempDir()
			if err := Generate(program, destination, Options{}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(renderCRD(program), "kind: "+kind+"\n") {
				t.Fatal("the API kind changed")
			}
			runGeneratedCommand(t, destination, "go", "build", "-mod=readonly", "./api/...")
		})
	}
}

func TestRejectLossyManifestDefaults(t *testing.T) {
	for _, char := range []rune{'\u007f', '\u0085', '\u009f', '\ufffe', '\uffff'} {
		program := ir.WorkerApplication()
		program.SpecFields = append(program.SpecFields, ir.SpecField{
			ID: "spec:message", Name: "message", Type: ir.StringType,
			Default: &ir.Constant{Type: ir.StringType, String: "before" + string(char) + "after"},
		})
		err := Generate(program, t.TempDir(), Options{})
		if err == nil || !strings.Contains(err.Error(), "spec.message") {
			t.Errorf("missing default diagnostic for %U: %v", char, err)
		}
	}
}
