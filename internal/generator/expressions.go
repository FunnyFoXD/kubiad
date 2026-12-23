package generator

import (
	"fmt"

	"github.com/FunnyFoXD/kubiad/internal/ir"
)

func renderExpression(program ir.Program, expression ir.Expression) (string, error) {
	switch expression.Kind {
	case ir.StringConstantExpression:
		return fmt.Sprintf("func() (string, error) { return %q, nil }()", expression.StringValue), nil
	case ir.IntConstantExpression:
		return fmt.Sprintf("func() (int32, error) { return %d, nil }()", expression.IntValue), nil
	case ir.BoolConstantExpression:
		return fmt.Sprintf("func() (bool, error) { return %t, nil }()", expression.BoolValue), nil
	case ir.SpecFieldReferenceExpression:
		field := specField(program, expression.FieldID)
		switch field.Type {
		case ir.StringType:
			if field.Required {
				return fmt.Sprintf("requiredString(application, %q)", field.Name), nil
			}
			fallback := ""
			if field.Default != nil {
				fallback = field.Default.String
			}
			return fmt.Sprintf("stringValue(application, %q, %q)", field.Name, fallback), nil
		case ir.IntType:
			if field.Required {
				return fmt.Sprintf("requiredInt32(application, %q)", field.Name), nil
			}
			fallback := int32(0)
			if field.Default != nil {
				fallback = field.Default.Int
			}
			return fmt.Sprintf("int32Value(application, %q, %d)", field.Name, fallback), nil
		case ir.BoolType:
			if field.Required {
				return fmt.Sprintf("requiredBool(application, %q)", field.Name), nil
			}
			fallback := false
			if field.Default != nil {
				fallback = field.Default.Bool
			}
			return fmt.Sprintf("boolValue(application, %q, %t)", field.Name, fallback), nil
		}
	case ir.ObservableReferenceExpression:
		switch expression.Property {
		case "ready":
			return "deploymentReady(deployment, desiredReplicas)", nil
		case "readyReplicas":
			return "func() (int32, error) { return deployment.Status.ReadyReplicas, nil }()", nil
		}
	}
	return "", fmt.Errorf("unsupported expression kind %q with type %q", expression.Kind, expression.Type)
}
