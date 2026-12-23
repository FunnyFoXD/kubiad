// Package generator renders operator artifacts from validated Kubiad IR
package generator

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/FunnyFoXD/kubiad/internal/ir"
	"github.com/FunnyFoXD/kubiad/internal/naming"
)

//go:embed templates/go.mod.tmpl
var moduleTemplate string

//go:embed templates/go.sum
var moduleChecksums string

type Options struct{ Module string }

// Generate writes a standalone operator project from validated IR
func Generate(program ir.Program, destination string, options Options) error {
	if err := program.Validate(); err != nil {
		return fmt.Errorf("validate IR: %w", err)
	}
	if len(program.Deployments) != 1 || len(program.Services) > 1 {
		return fmt.Errorf("the current generator supports one deployment and at most one service")
	}
	if err := validateManifestDefaults(program); err != nil {
		return err
	}
	reconciler, err := renderReconciler(program)
	if err != nil {
		return fmt.Errorf("render reconciler: %w", err)
	}
	if options.Module == "" {
		options.Module = "generated.kubiad.local/" + strings.ToLower(program.Operator.Name)
	}
	if err := validateModule(options.Module); err != nil {
		return err
	}
	for _, part := range []string{program.API.Group, program.API.Version, program.API.Kind, program.API.Plural} {
		if !safePathElement(part) {
			return fmt.Errorf("invalid API identity component %q", part)
		}
	}
	files := map[string]string{
		"go.mod":                            strings.Replace(moduleTemplate, "{{module}}", options.Module, 1),
		"go.sum":                            moduleChecksums,
		"api/v1alpha1/types.go":             renderAPI(program),
		"cmd/main.go":                       renderManager(program, options.Module),
		"internal/controller/plan.go":       renderControllerPlan(program),
		"internal/controller/reconciler.go": reconciler,
		"config/crd/bases/" + program.API.Group + "_" + program.API.Plural + ".yaml": renderCRD(program),
		"config/crd/kustomization.yaml":                                              renderCRDKustomization(program),
		"config/rbac/role.yaml":                                                      renderRBAC(program),
		"config/rbac/kustomization.yaml":                                             renderRBACKustomization(),
		"config/rbac/service_account.yaml":                                           renderServiceAccount(),
		"config/rbac/role_binding.yaml":                                              renderRoleBinding(),
		"config/manager/kustomization.yaml":                                          renderManagerKustomization(),
		"config/manager/manager.yaml":                                                renderManagerDeployment(),
		"config/default/kustomization.yaml":                                          renderDefaultKustomization(program),
		"config/default/namespace.yaml":                                              renderNamespace(),
		"config/samples/" + program.API.Group + "_" + program.API.Version + "_" + strings.ToLower(program.API.Kind) + ".yaml": renderSample(program),
		"Dockerfile": renderDockerfile(),
	}
	return writeProject(destination, files)
}

func renderAPI(program ir.Program) string {
	kind := naming.GoField(program.API.Kind)
	var output strings.Builder
	fmt.Fprintln(&output, "package v1alpha1")
	fmt.Fprintf(&output, "\ntype %sSpec struct {\n", kind)
	for _, field := range program.SpecFields {
		fmt.Fprintf(&output, "\t%s %s\n", naming.GoField(field.Name), goType(field.Type))
	}
	fmt.Fprintf(&output, "}\n\ntype %sStatus struct {\n", kind)
	for _, field := range program.StatusFields {
		fmt.Fprintf(&output, "\t%s %s\n", naming.GoField(field.Name), goType(field.Type))
	}
	fmt.Fprintf(&output, "}\n\ntype %s struct {\n\tSpec %sSpec\n\tStatus %sStatus\n}\n", kind, kind, kind)
	return output.String()
}

func requiredSpecFields(program ir.Program) []ir.SpecField {
	var required []ir.SpecField
	for _, field := range program.SpecFields {
		if field.Required {
			required = append(required, field)
		}
	}
	return required
}

func renderCRD(program ir.Program) string {
	var output strings.Builder
	api := program.API
	fmt.Fprintf(&output, `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: %s.%s
spec:
  group: %s
  names:
    kind: %s
    listKind: %sList
    plural: %s
    singular: %s
  scope: Namespaced
  versions:
    - name: %s
      served: true
      storage: true
`, api.Plural, api.Group, yamlIdentifier(api.Group), yamlIdentifier(api.Kind), api.Kind,
		yamlIdentifier(api.Plural), yamlIdentifier(strings.ToLower(api.Kind)), yamlIdentifier(api.Version))
	if len(program.StatusFields) > 0 {
		fmt.Fprintln(&output, "      additionalPrinterColumns:")
		for _, field := range program.StatusFields {
			fmt.Fprintf(&output, "        - jsonPath: .status.%s\n          name: %s\n          type: %s\n", field.Name, yamlIdentifier(naming.GoField(field.Name)), yamlType(field.Type))
		}
		fmt.Fprintln(&output, "      subresources:\n        status: {}")
	}
	output.WriteString(`      schema:
        openAPIV3Schema:
          type: object
          properties:
            apiVersion:
              type: string
            kind:
              type: string
            metadata:
              type: object
            spec:
              type: object
`)
	if len(program.SpecFields) > 0 {
		fmt.Fprintln(&output, "              properties:")
	}
	for _, field := range program.SpecFields {
		writeSchemaField(&output, field.Name, field.Type)
		if field.Type == ir.StringType && field.Required {
			fmt.Fprintln(&output, "                  minLength: 1")
		}
		if field.Default != nil {
			fmt.Fprintln(&output, "                  default: "+yamlConstant(*field.Default))
		}
		if field.Constraints.Minimum != nil {
			fmt.Fprintf(&output, "                  minimum: %d\n", *field.Constraints.Minimum)
		}
		if field.Constraints.Maximum != nil {
			fmt.Fprintf(&output, "                  maximum: %d\n", *field.Constraints.Maximum)
		}
	}
	required := requiredSpecFields(program)
	if len(required) > 0 {
		fmt.Fprintln(&output, "              required:")
		for _, field := range required {
			fmt.Fprintf(&output, "                - %s\n", yamlIdentifier(field.Name))
		}
	}
	if len(program.StatusFields) > 0 {
		fmt.Fprintln(&output, "            status:\n              type: object\n              properties:")
		for _, field := range program.StatusFields {
			writeSchemaField(&output, field.Name, field.Type)
		}
	}
	if len(required) > 0 {
		fmt.Fprintln(&output, "          required:\n            - spec")
	}
	return output.String()
}

func writeSchemaField(output *strings.Builder, name string, typ ir.Type) {
	fmt.Fprintf(output, "                %s:\n                  type: %s\n", yamlIdentifier(name), yamlType(typ))
	if typ == ir.IntType {
		fmt.Fprintln(output, "                  format: int32")
	}
}

func renderControllerPlan(program ir.Program) string {
	var output strings.Builder
	output.WriteString(`package controller

type ResourcePlan struct {
	ID string
	Kind string
	Name string
}

type AssignmentPlan struct {
	TargetField string
	Expression string
}

type RulePlan struct {
	Condition string
	Assignments []AssignmentPlan
}

type ReconcilePlan struct {
	Resources []ResourcePlan
	Rules []RulePlan
	Otherwise []AssignmentPlan
}

type DeploymentStatus struct {
	Deleting bool
	Generation int64
	ObservedGeneration int64
	UpdatedReplicas int32
	Replicas int32
	AvailableReplicas int32
	ReadyReplicas int32
}

func EvaluateStatus(status DeploymentStatus, desiredReplicas int32) (string, int32) {
	if status.Deleting || status.ObservedGeneration < status.Generation ||
		status.UpdatedReplicas != desiredReplicas || status.Replicas != desiredReplicas ||
		status.AvailableReplicas != desiredReplicas {
		return "Progressing", status.ReadyReplicas
	}
	return "Ready", status.ReadyReplicas
}

func Plan() ReconcilePlan {
	return ReconcilePlan{
		Resources: []ResourcePlan{
`)
	for _, deployment := range program.Deployments {
		fmt.Fprintf(&output, "{ID: %q, Kind: %q, Name: %q},\n", deployment.ID, "Deployment", deployment.Name)
	}
	for _, service := range program.Services {
		fmt.Fprintf(&output, "{ID: %q, Kind: %q, Name: %q},\n", service.ID, "Service", service.Name)
	}
	writeAssignments := func(assignments []ir.StatusAssignment) {
		for _, assignment := range assignments {
			fmt.Fprintf(&output, "{TargetField: %q, Expression: %q},\n", assignment.TargetFieldID, describeExpression(assignment.Value))
		}
	}
	output.WriteString("},\nRules: []RulePlan{\n")
	for _, rule := range program.Reconcile.Rules {
		fmt.Fprintf(&output, "{\nCondition: %q,\nAssignments: []AssignmentPlan{\n", describeExpression(rule.Condition))
		writeAssignments(rule.Assignments)
		output.WriteString("},\n},\n")
	}
	output.WriteString("},\nOtherwise: []AssignmentPlan{\n")
	if program.Reconcile.Otherwise != nil {
		writeAssignments(program.Reconcile.Otherwise.Assignments)
	}
	output.WriteString("},\n}\n}\n")
	return output.String()
}

func describeExpression(expression ir.Expression) string {
	switch expression.Kind {
	case ir.SpecFieldReferenceExpression:
		return string(expression.FieldID)
	case ir.ObservableReferenceExpression:
		return string(expression.ResourceID) + "." + expression.Property
	case ir.StringConstantExpression:
		return expression.StringValue
	case ir.IntConstantExpression:
		return fmt.Sprintf("%d", expression.IntValue)
	case ir.BoolConstantExpression:
		return strconv.FormatBool(expression.BoolValue)
	default:
		return string(expression.Kind)
	}
}

func renderRBAC(program ir.Program) string {
	group := yamlIdentifier(program.API.Group)
	output := fmt.Sprintf("apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRole\nmetadata:\n  name: kubiad-manager-role\nrules:\n  - apiGroups:\n      - %s\n    resources:\n      - %s\n    verbs:\n      - get\n      - list\n      - watch\n", group, yamlIdentifier(program.API.Plural))
	if len(program.StatusFields) > 0 {
		output += fmt.Sprintf("  - apiGroups:\n      - %s\n    resources:\n      - %s/status\n    verbs:\n      - update\n", group, program.API.Plural)
	}
	if len(program.Deployments) > 0 {
		output += fmt.Sprintf("  - apiGroups:\n      - %s\n    resources:\n      - %s/finalizers\n    verbs:\n      - update\n", group, program.API.Plural)
		output += "  - apiGroups:\n      - apps\n    resources:\n      - deployments\n    verbs:\n      - create\n      - get\n      - list\n      - update\n      - watch\n"
	}
	if len(program.Services) > 0 {
		output += "  - apiGroups:\n      - \"\"\n    resources:\n      - services\n    verbs:\n      - create\n      - get\n      - list\n      - update\n      - watch\n"
	}
	return output
}

func goType(typ ir.Type) string {
	if typ == ir.IntType {
		return "int32"
	}
	if typ == ir.BoolType {
		return "bool"
	}
	return "string"
}

func yamlType(typ ir.Type) string {
	if typ == ir.IntType {
		return "integer"
	}
	if typ == ir.BoolType {
		return "boolean"
	}
	return "string"
}

// validateManifestDefaults rejects characters that Kustomize loses during YAML conversion
func validateManifestDefaults(program ir.Program) error {
	for _, field := range program.SpecFields {
		if field.Default == nil || field.Type != ir.StringType {
			continue
		}
		for _, r := range field.Default.String {
			if (r >= 0x7f && r <= 0x9f) || r == 0xfffe || r == 0xffff {
				return fmt.Errorf("spec.%s default contains %U which cannot be preserved by Kustomize", field.Name, r)
			}
		}
	}
	return nil
}

func yamlConstant(value ir.Constant) string {
	if value.Type == ir.StringType {
		return strconv.QuoteToASCII(value.String)
	}
	if value.Type == ir.BoolType {
		return strconv.FormatBool(value.Bool)
	}
	return strconv.FormatInt(int64(value.Int), 10)
}

// yamlIdentifier keeps names that YAML could interpret as scalars in string form
func yamlIdentifier(name string) string {
	lower := strings.ToLower(name)
	if lower == "" || lower[0] < 'a' || lower[0] > 'z' {
		return strconv.Quote(name)
	}
	switch lower {
	case "y", "yes", "on", "true", "n", "no", "off", "false", "null":
		return strconv.Quote(name)
	}
	return name
}
