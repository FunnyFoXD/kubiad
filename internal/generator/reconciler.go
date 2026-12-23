package generator

import (
	_ "embed"
	"strconv"
	"strings"
	"text/template"

	"github.com/FunnyFoXD/kubiad/internal/ir"
	"github.com/FunnyFoXD/kubiad/internal/naming"
)

//go:embed templates/reconciler.go.tmpl
var reconcilerSource string

var reconcilerTemplate = template.Must(template.New("reconciler.go").Funcs(template.FuncMap{
	"quote":      strconv.Quote,
	"expression": renderExpression,
	"status":     renderStatusEvaluation,
}).Parse(reconcilerSource))

type reconcilerData struct {
	Program        ir.Program
	Deployment     ir.Deployment
	DeploymentName string
	PortName       string
	Service        *ir.Service
	ServiceName    string
}

func renderReconciler(program ir.Program) (string, error) {
	deployment := program.Deployments[0]
	name := naming.KubernetesPart(deployment.Name)
	data := reconcilerData{
		Program:        program,
		Deployment:     deployment,
		DeploymentName: name,
		PortName:       strings.TrimRight(name[:min(15, len(name))], "-"),
	}
	if len(program.Services) == 1 {
		data.Service = &program.Services[0]
		data.ServiceName = naming.KubernetesPart(data.Service.Name)
	}

	var source strings.Builder
	if err := reconcilerTemplate.Execute(&source, data); err != nil {
		return "", err
	}
	return source.String(), nil
}

func specField(program ir.Program, id ir.FieldID) ir.SpecField {
	for _, field := range program.SpecFields {
		if field.ID == id {
			return field
		}
	}
	panic("validated IR refers to an unknown spec field")
}

func statusField(program ir.Program, id ir.FieldID) ir.StatusField {
	for _, field := range program.StatusFields {
		if field.ID == id {
			return field
		}
	}
	panic("validated IR refers to an unknown status field")
}
