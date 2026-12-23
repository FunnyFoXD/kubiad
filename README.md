# Kubiad

[![Evaluation](https://github.com/FunnyFoXD/kubiad/actions/workflows/evaluation.yml/badge.svg?branch=dev)](https://github.com/FunnyFoXD/kubiad/actions/workflows/evaluation.yml)
[![Go 1.26.1](https://img.shields.io/badge/Go-1.26.1-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

Kubiad compiles a `.kbi` file into a Kubernetes operator written in Go.
Each instance of your custom resource owns one Deployment and, optionally,
a ClusterIP Service. The generated operator runs on controller-runtime.
The controller runs independently of the compiler.

[Try it in kind](docs/prototype-demo.md) · [Examples](examples) · [Changelog](CHANGELOG.md) · [Releases](https://github.com/FunnyFoXD/kubiad/releases)

## A worker with a replica limit

Here is a compact version of [WorkerApplication](examples/worker-application.kbi).
The user supplies an image. If they omit `replicas`, Kubernetes defaults it
to one. Setting it to zero scales the worker down.

```text
operator WorkerApplication {
    api {
        group = "apps.kubiad.dev"
        version = "v1alpha1"
        kind = "WorkerApplication"
    }
    spec {
        image: string { required }
        replicas: int { default = 1 range = 0..10 }
    }
    status {
        phase: string
        readyReplicas: int
    }
    resources {
        deployment worker {
            image = spec.image
            replicas = spec.replicas
        }
    }
    reconcile {
        when deployment.worker.ready {
            status.phase = "Ready"
            status.readyReplicas = deployment.worker.readyReplicas
        }
        otherwise {
            status.phase = "Progressing"
            status.readyReplicas = deployment.worker.readyReplicas
        }
    }
}
```

Suppose the user requests five replicas and only two are ready. The
Deployment should still aim for five. Kubiad rejects
`replicas = deployment.worker.readyReplicas` even though both counts are
integers. You can read observations in conditions and status assignments.
Desired resource properties take values from `spec` or literals.

## Build your first operator

Use Go 1.26.1 or later. Run these commands from the repository root.
You can build and inspect the project without a Kubernetes cluster.

```sh
go build -o bin/kubiad ./cmd/kubiad
./bin/kubiad version
./bin/kubiad check examples/worker-application.kbi
./bin/kubiad build examples/worker-application.kbi --output generated/worker --module example.test/worker
go -C generated/worker build -o ../../bin/worker-manager ./cmd
```

`bin/kubiad` is the compiler. `bin/worker-manager` is the controller you
can run against a cluster. To install the compiler on your Go binary path,
run `go install ./cmd/kubiad`.

Choose a new or empty directory for `--output` each time. `--module` sets
the Go module path and internal imports. Kubiad writes both `go.mod` and
`go.sum`. Go may need to download dependencies on the first build.

**Upgrading an existing operator?** Generate a fresh project from the
same `.kbi` file and module path. Compare it with the previous project
before rebuilding and deploying the controller. See the
[upgrade notes](CHANGELOG.md#upgrading-from-v010).

To see a diagnostic, run the two commands individually. The first should
exit with status 1 and point to line 20. The second should print `valid`.

```sh
./bin/kubiad check testdata/analysis/invalid/P-01.kbi
./bin/kubiad check testdata/analysis/valid/P-01.kbi
```

### Windows (PowerShell)

If a [release](https://github.com/FunnyFoXD/kubiad/releases) includes
Windows builds, choose the ZIP ending in `_windows_amd64.zip` for Intel
or AMD x64 PCs, or `_windows_arm64.zip` for Windows on ARM. Extract
`kubiad.exe` into `bin` in the repository root. To build it from source, run
`go build -o .\bin\kubiad.exe ./cmd/kubiad`.

Run these commands from the repository root. Use backslashes for Windows
paths and forward slashes in the Go module name.

```powershell
.\bin\kubiad.exe version
.\bin\kubiad.exe check .\examples\worker-application.kbi
.\bin\kubiad.exe build .\examples\worker-application.kbi --output .\generated\worker --module example.test/worker
```

The generated Dockerfile still targets Linux containers.

## What the compiler checks

```mermaid
flowchart LR
    A[".kbi source"] --> B["Lexer and parser"]
    B -->|AST| C["Name and type checks"]
    C --> D["Validated IR"]
    D -->|build| E["Go project"]
    D -->|build| F["Kubernetes manifests"]
```

`check` stops at the validated intermediate representation (IR).
The [frontend](internal/parser) resolves field and resource names, checks
types and tracks when values become available and where they come from.
The [IR validator](internal/ir/validate.go) checks the CRD group, version
and kind even for programs built directly in Go. During `build`, the
[generator](internal/generator) enforces the resource limits, rejects
unsupported characters in string defaults and formats the Go sources.

Fields can be `string`, `int` (32-bit) or `bool`. Each `when` condition must
be a boolean evaluated during reconciliation. The first matching branch
wins. If you use `when`, supply an `otherwise` branch. Every branch must
assign each status field exactly once. You can omit both `status` and
`reconcile` for an operator that only manages resources.

## Inside the generated project

| Path | What to inspect |
| --- | --- |
| `config/crd/bases/` | API schema, required fields, defaults and bounds |
| `internal/controller/reconciler.go` | Resource creation, updates and status rules |
| `api/v1alpha1/types.go` | Go declarations for the custom resource |
| `config/rbac/` | ServiceAccount, ClusterRole and binding |
| `cmd/main.go` and `Dockerfile` | Manager entry point and container build |
| `config/default/` | Kustomize entry point for installation |

Try changing `default = 1` to `default = 3` in a copy of the example.
Generate a second project with the same `--module` and compare the two
directories. The CRD default and the controller's fallback both change.

For a live run, follow the [kind walkthrough](docs/prototype-demo.md).
It covers image loading, scaling and recovery after deleting a Deployment.
The generated manager manifest uses `controller:latest` as a placeholder.

## Examples and limits

| Program | Resources per instance | Port |
| --- | --- | --- |
| [WorkerApplication](examples/worker-application.kbi) | Deployment | None |
| [WebApplication](examples/web-application.kbi) | Deployment and Service | Defaults to 8080 |
| [ScalableWebApplication](examples/scalable-web-application.kbi) | Deployment and Service | Required |

Each file declares one operator. A Service targets a declared Deployment
with a container port. All three examples accept zero replicas. Scaling
is driven by `spec.replicas`. The compiler does not generate an autoscaler
or support arbitrary Go expressions. It checks literal bounds at compile
time. The API server enforces the generated schema on individual objects.

A field without a `range` can still supply an invalid port. For example,
if `spec.port` is `0`, the generated controller reports the error before
creating or updating either child. It only updates an existing Deployment
or Service if the controller owner reference matches the current instance.

## Tests

```sh
go test ./... -count=1
```

The standard suite checks [valid and invalid programs](testdata/analysis),
compares generated files with [reviewed snapshots](testdata/codegen),
and builds the generated and [hand-written](benchmarks/kubebuilder)
operators. The integration suites run separately.

- [envtest](docs/integration-tests.md) runs the same API checks against
  all six implementations, including [RBAC checks](docs/rbac-evaluation.md).
- [kind](docs/kind-tests.md) runs the three generated controllers with
  real Pods and checks HTTP routing for the web examples.

See [development notes](docs/development.md) for snapshot updates and
release builds, and [evaluation reports](docs/evaluation.md) for CI logs
and reproducible test commands.

## License

[Apache License 2.0](LICENSE)
