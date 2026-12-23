package ir

import (
	"strings"
	"testing"
)

func TestReferenceProgramsAreValid(t *testing.T) {
	for name, program := range map[string]Program{
		"WebApplication":         WebApplication(),
		"WorkerApplication":      WorkerApplication(),
		"ScalableWebApplication": ScalableWebApplication(),
	} {
		t.Run(name, func(t *testing.T) {
			if err := program.Validate(); err != nil {
				t.Fatalf("validation failed: %v", err)
			}
		})
	}
}

func TestValidateRejectsObservedDesiredDependency(t *testing.T) {
	program := WebApplication()
	program.Deployments[0].Replicas = observableReference("deployment:application", "readyReplicas", IntType)

	err := program.Validate()
	if err == nil || !strings.Contains(err.Error(), "observed value cannot define desired state") {
		t.Fatalf("validate error = %v, want observed desired dependency error", err)
	}
}

func TestValidateRequiresOtherwiseForStatusCoverage(t *testing.T) {
	program := WebApplication()
	program.Reconcile.Otherwise = nil

	err := program.Validate()
	if err == nil || !strings.Contains(err.Error(), "requires otherwise") {
		t.Fatalf("validate error = %v, want missing otherwise error", err)
	}
}

func TestValidateRejectsStatusWithoutReconcile(t *testing.T) {
	program := WebApplication()
	program.Reconcile = Reconcile{}
	err := program.Validate()
	if err == nil || !strings.Contains(err.Error(), "is not assigned on every reconcile path") {
		t.Fatalf("Validate() error = %v, want unassigned status error", err)
	}
}

func TestValidateRejectsCorpusStaticCases(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(*Program)
		contains string
	}{
		{
			name: "P-01 observed ready replicas define desired deployment replicas",
			mutate: func(program *Program) {
				program.Deployments[0].Replicas = observableReference("deployment:application", "readyReplicas", IntType)
			},
			contains: "observed value cannot define desired state",
		},
		{
			name: "observed ready replicas define desired service port",
			mutate: func(program *Program) {
				program.Services[0].Port = observableReference("deployment:application", "readyReplicas", IntType)
			},
			contains: "observed value cannot define desired state",
		},
		{
			name: "T-01 string assigned to deployment replicas",
			mutate: func(program *Program) {
				program.Deployments[0].Replicas = specReference("spec:image", StringType)
			},
			contains: "expression has type \"string\", want \"int\"",
		},
		{
			name: "T-03 reconcile condition is not bool",
			mutate: func(program *Program) {
				program.Reconcile.Rules[0].Condition = specReference("spec:replicas", IntType)
			},
			contains: "reconcile condition must be a reconcile-time bool",
		},
		{
			name: "V-02 range lower bound exceeds upper bound",
			mutate: func(program *Program) {
				minimum, maximum := int32(10), int32(1)
				program.SpecFields[1].Constraints = Constraints{Minimum: &minimum, Maximum: &maximum}
			},
			contains: "has an invalid range",
		},
		{
			name: "V-03 default exceeds declared maximum",
			mutate: func(program *Program) {
				program.SpecFields[1].Default = &Constant{Type: IntType, Int: 11}
			},
			contains: "is above its maximum",
		},
		{
			name: "R-01 service targets an unknown deployment",
			mutate: func(program *Program) {
				program.Services[0].TargetDeploymentID = "deployment:backend"
			},
			contains: "targets unknown deployment",
		},
		{
			name: "R-03 service target has no container port",
			mutate: func(program *Program) {
				program.Deployments[0].ContainerPort = nil
			},
			contains: "targets deployment without a container port",
		},
		{
			name: "duplicate deployment identifier",
			mutate: func(program *Program) {
				program.Deployments = append(program.Deployments, program.Deployments[0])
			},
			contains: "duplicate deployment",
		},
		{
			name: "S-02 otherwise leaves status field unassigned",
			mutate: func(program *Program) {
				program.Reconcile.Otherwise.Assignments = program.Reconcile.Otherwise.Assignments[:1]
			},
			contains: "is not assigned on every reconcile path",
		},
		{
			name: "branch assigns one status field twice",
			mutate: func(program *Program) {
				assignment := program.Reconcile.Rules[0].Assignments[0]
				program.Reconcile.Rules[0].Assignments = append(program.Reconcile.Rules[0].Assignments, assignment)
			},
			contains: "is assigned more than once",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := WebApplication()
			test.mutate(&program)

			err := program.Validate()
			if err == nil || !strings.Contains(err.Error(), test.contains) {
				t.Fatalf("Validate() error = %v, want message containing %q", err, test.contains)
			}
		})
	}
}

func TestValidateRejectsMalformedIR(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Program)
		want   string
	}{
		{"reconcile-time bool literal as condition", func(p *Program) {
			p.Reconcile.Rules[0].Condition = Expression{Kind: BoolConstantExpression, Type: BoolType, BindingTime: ReconcileTime, Provenance: Desired, BoolValue: true}
		}, "invalid bool constant"},
		{"reconcile-time string literal", func(p *Program) {
			p.Reconcile.Rules[0].Assignments[0].Value.BindingTime = ReconcileTime
		}, "invalid string constant"},
		{"unstaged int literal", func(p *Program) {
			p.Deployments[0].Replicas = Expression{Kind: IntConstantExpression, Type: IntType, Provenance: Desired, IntValue: 1}
		}, "invalid int constant"},
		{"nonprimitive spec type", func(p *Program) {
			p.SpecFields = append(p.SpecFields, SpecField{ID: "spec:other", Name: "other", Type: DeploymentReferenceType})
		}, "unsupported spec field type"},
		{"nonprimitive status type", func(p *Program) {
			p.StatusFields = append(p.StatusFields, StatusField{ID: "status:other", Name: "other", Type: "unknown"})
		}, "unsupported status field type"},
		{"string range", func(p *Program) {
			p.SpecFields[0].Constraints = Constraints{Minimum: int32Pointer(1)}
		}, "range is only valid for int fields"},
		{"duplicate spec name", func(p *Program) {
			p.SpecFields[1].Name = "image"
		}, "duplicate spec field"},
		{"spec Go collision", func(p *Program) {
			p.SpecFields[1].Name = "Image"
		}, "collide after Go name normalization"},
		{"status Go collision", func(p *Program) {
			p.StatusFields[1].Name = "Phase"
		}, "collide after Go name normalization"},
		{"spec and status name overlap", func(p *Program) {
			p.StatusFields[0].Name = "image"
		}, "declared in both spec and status"},
		{"resource names across kinds", func(p *Program) {
			p.Services[0].Name = p.Deployments[0].Name
		}, "use the same name"},
		{"deployment collision", func(p *Program) {
			d := p.Deployments[0]
			d.ID, d.Name = "deployment:other", "Application"
			p.Deployments = append(p.Deployments, d)
		}, "collide after Kubernetes name normalization"},
		{"service collision", func(p *Program) {
			s := p.Services[0]
			s.ID, s.Name = "service:other", "ApplicationService"
			p.Services = append(p.Services, s)
		}, "collide after Kubernetes name normalization"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := WebApplication()
			test.mutate(&program)
			if err := program.Validate(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() = %v, want %q", err, test.want)
			}
		})
	}
}

func TestReferenceLiteralsAreCompileTime(t *testing.T) {
	for _, p := range []Program{WebApplication(), WorkerApplication(), ScalableWebApplication()} {
		for _, x := range []Expression{p.Reconcile.Rules[0].Assignments[0].Value, p.Reconcile.Otherwise.Assignments[0].Value} {
			if x.BindingTime != CompileTime {
				t.Errorf("%s: literal %q has binding time %q", p.API.Kind, x.StringValue, x.BindingTime)
			}
		}
	}
}
