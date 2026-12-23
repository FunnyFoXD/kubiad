package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FunnyFoXD/kubiad/internal/ir"
)

func TestGeneratedReconcileLifecycle(t *testing.T) {
	destination := t.TempDir()
	program := ir.WebApplication()
	program.Deployments[0].Name = "Application"
	program.Services[0].Name = "application_Service"
	program.SpecFields = append(program.SpecFields, ir.SpecField{
		ID: "spec:servicePort", Name: "servicePort", Type: ir.IntType, Default: &ir.Constant{Type: ir.IntType, Int: 80},
	})
	program.Services[0].Port.FieldID = "spec:servicePort"
	for i := range program.SpecFields {
		program.SpecFields[i].Constraints = ir.Constraints{}
	}
	if err := Generate(program, destination, Options{Module: "example.test/lifecycle"}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join("testdata", "reconcile-lifecycle_test.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	writeGeneratedTestFile(t, destination, string(content))
	testGeneratedProject(t, destination)
}
