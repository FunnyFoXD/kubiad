package generator

import (
	"fmt"
	"strings"

	"github.com/FunnyFoXD/kubiad/internal/ir"
)

func renderManager(program ir.Program, module string) string {
	return fmt.Sprintf(strings.Join([]string{
		"package main",
		"",
		"import (",
		"\t\"flag\"",
		"\t\"os\"",
		"",
		"\tappsv1 \"k8s.io/api/apps/v1\"",
		"\tcorev1 \"k8s.io/api/core/v1\"",
		"\t\"k8s.io/apimachinery/pkg/runtime\"",
		"\tclientgoscheme \"k8s.io/client-go/kubernetes/scheme\"",
		"\tctrl \"sigs.k8s.io/controller-runtime\"",
		"\t\"sigs.k8s.io/controller-runtime/pkg/log/zap\"",
		"",
		"\t%q",
		")",
		"",
		"func main() {",
		"\toptions := zap.Options{}",
		"\toptions.BindFlags(flag.CommandLine)",
		"\tflag.Parse()",
		"\tctrl.SetLogger(zap.New(zap.UseFlagOptions(&options)))",
		fmt.Sprintf("\tctrl.Log.WithName(\"setup\").Info(\"Starting operator\", \"kind\", %q, \"apiVersion\", %q)", program.API.Kind, program.API.Group+"/"+program.API.Version),
		"\tscheme := runtime.NewScheme()",
		"\tif err := clientgoscheme.AddToScheme(scheme); err != nil { fail(err) }",
		"\tif err := appsv1.AddToScheme(scheme); err != nil { fail(err) }",
		"\tif err := corev1.AddToScheme(scheme); err != nil { fail(err) }",
		"\tmanager, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{Scheme: scheme})",
		"\tif err != nil { fail(err) }",
		"\treconciler := &controller.Reconciler{Client: manager.GetClient(), Scheme: manager.GetScheme()}",
		"\tif err := reconciler.SetupWithManager(manager); err != nil { fail(err) }",
		"\tif err := manager.Start(ctrl.SetupSignalHandler()); err != nil { fail(err) }",
		"}",
		"",
		"func fail(err error) {",
		"\tctrl.Log.WithName(\"setup\").Error(err, \"Operator stopped\")",
		"\tos.Exit(1)",
		"}",
	}, "\n"), module+"/internal/controller")
}

func renderSample(program ir.Program) string {
	var output strings.Builder
	fmt.Fprintf(&output, "apiVersion: %s/%s\nkind: %s\nmetadata:\n  name: example-%s\n", program.API.Group, program.API.Version, yamlIdentifier(program.API.Kind), strings.ToLower(program.API.Kind))
	required := requiredSpecFields(program)
	if len(required) == 0 {
		output.WriteString("spec: {}\n")
		return output.String()
	}
	output.WriteString("spec:\n")
	for _, field := range required {
		name := yamlIdentifier(field.Name)
		switch field.Type {
		case ir.StringType:
			fmt.Fprintf(&output, "  %s: example:latest\n", name)
		case ir.IntType:
			value := int32(1)
			if field.Constraints.Minimum != nil {
				value = max(value, *field.Constraints.Minimum)
			}
			if field.Constraints.Maximum != nil {
				value = min(value, *field.Constraints.Maximum)
			}
			fmt.Fprintf(&output, "  %s: %d\n", name, value)
		case ir.BoolType:
			fmt.Fprintf(&output, "  %s: true\n", name)
		}
	}
	return output.String()
}
