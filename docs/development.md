# Working on Kubiad

Run the commands below from the repository root. CI uses Go 1.26.1.
The compiler uses the standard library. The generated projects and the
Kubebuilder baselines have their own Go modules.

## Check a change

```sh
go test ./... -count=1
go vet -tags=envtest,kind ./...
go build ./...
```

For a parser change, start with the [diagnostic corpus](../testdata/analysis).
Each executable case has two inputs. The invalid one must fail at the
expected position, and the corrected one must produce valid IR.

```sh
go test ./internal/parser -run '^TestStaticAnalysisCorpus$/^P-01$' -count=1 -v
go test ./cmd/kubiad -run '^TestCorpusSourceCommands$' -count=1 -v
```

For a generator change, check both inputs to the backend. The reference
programs in [internal/ir](../internal/ir) are Go values. The programs in
[examples](../examples) pass through the lexer, parser and semantic checks
first. Both paths should produce the same files for the same module path.

```sh
go test ./internal/generator -run 'TestGenerateOperatorGoldens|TestSourceProjectsMatchGoldens|TestOperatorGoldensBuild' -count=1
go test ./internal/generator -run '^TestGeneratedReconcile' -count=1
```

The CLI also accepts `generate-web-application`, `generate-worker-application`
and `generate-scalable-web-application` to exercise the reference IR directly.
Use `build` when testing a change to a `.kbi` file.

## Change the generated controller

Start with [reconciler.go](../internal/generator/reconciler.go). It prepares
names for the Deployment, its port and the optional Service from validated IR.
The [Go template](../internal/generator/templates/reconciler.go.tmpl)
contains the reconciliation loop and the helpers that run in the cluster.
[expressions.go](../internal/generator/expressions.go) emits Go expressions
for literals, spec fields and observations.
[status.go](../internal/generator/status.go) turns the ordered `when`
branches into Go control flow.

For example, to change how the controller handles an existing Service,
look for `setChildOwner` in the template. The same guard protects Deployments.
Add a case to the [lifecycle fixture](../internal/generator/testdata/reconcile-lifecycle_test.go.txt)
and run it against a freshly generated project with a fake Kubernetes client.

```sh
go test ./internal/generator -run '^TestGeneratedReconcileLifecycle$' -count=1
```

## Update generated projects

The [snapshots](../testdata/codegen) include every generated file. When
changing the output on purpose, run the following commands with a clean
snapshot directory. The first command **replaces all three snapshot trees**.

```sh
env UPDATE_GOLDEN=1 go test ./internal/generator -run '^TestGenerateOperatorGoldens$' -count=1
git status --short testdata/codegen
git diff -- testdata/codegen
```

Review new files as well as the diff. Rerun the generator tests above
without `UPDATE_GOLDEN`. Go formatting can change between toolchain
versions, so use the same Go version as CI when updating snapshots.

## Change operator dependencies

The generator [embeds](https://pkg.go.dev/embed) the module files
[go.mod.tmpl](../internal/generator/templates/go.mod.tmpl) and
[go.sum](../internal/generator/templates/go.sum). Only the module path
varies across generated projects. They share the same direct dependencies.
[go/format](https://pkg.go.dev/go/format) formats the Go files in memory
before Kubiad creates the output directory.

To update dependencies, generate a fresh web project and make the version
changes in that project's `go.mod`. Use an empty `generated/deps` directory.

```sh
go run ./cmd/kubiad build examples/web-application.kbi --output generated/deps --module example.test/deps
```

After editing the module, run these commands from the Kubiad root.

```sh
go -C generated/deps mod tidy
go -C generated/deps build -mod=readonly ./...
sed '1s|^module .*|module {{module}}|' generated/deps/go.mod > internal/generator/templates/go.mod.tmpl
cp generated/deps/go.sum internal/generator/templates/go.sum
```

Regenerate and inspect the snapshots, then run the tests. Each untouched
snapshot must build with `-mod=readonly` and pass
[`go mod tidy -diff`](https://go.dev/ref/mod#go-mod-tidy). Tests that inject
extra Go test files can need additional dependencies, so those tests run
`tidy` in their own temporary copies.

For changes to reconciliation or manifests, run the [API tests](integration-tests.md)
and [cluster tests](kind-tests.md). The [evaluation guide](evaluation.md)
describes the reports produced by GitHub Actions.

## Check GitHub Actions

The Ubuntu runner has ShellCheck installed. If you run actionlint without
ShellCheck, it skips the shell scripts in the workflow. To check both YAML
and shell commands locally, run the [actionlint image](https://github.com/rhysd/actionlint/blob/v1.7.11/Dockerfile)
from the repository root.

```sh
docker run --rm --network=none -v "$PWD/.github/workflows:/workflows:ro" rhysd/actionlint:1.7.11 /workflows/evaluation.yml /workflows/cli-archives.yml
```

## CLI archives

The [CLI archives workflow](../.github/workflows/cli-archives.yml) builds
the compiler for Linux, macOS and Windows on amd64 and arm64. It runs
on pull requests into `dev` or `main` and on pushes of `v*` tags. You can also
[start it manually](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).
Branch builds use `dev`. A tag build takes its version from the tag.

| Platform | Archive name | Files |
| --- | --- | --- |
| Linux | `kubiad_<version>_linux_<arch>.tar.gz` | `kubiad`, `LICENSE` |
| macOS | `kubiad_<version>_darwin_<arch>.tar.gz` | `kubiad`, `LICENSE` |
| Windows | `kubiad_<version>_windows_<arch>.zip` | `kubiad.exe`, `LICENSE` |

The package job builds all six binaries and writes one `SHA256SUMS` file.
Two [Windows runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)
download that job's artifact. Each verifies its ZIP checksum, extracts
the CLI, checks its version and generates the worker example.
The output path contains a space to exercise PowerShell argument handling.

To check a candidate locally, use the same linker variable as the
workflow. Substitute the version you are preparing.

```sh
env CGO_ENABLED=0 go build -trimpath -ldflags '-X main.version=v0.1.1' -o bin/kubiad ./cmd/kubiad
./bin/kubiad version
./bin/kubiad check examples/worker-application.kbi
```

## Publish a release

1. Review the [changelog](../CHANGELOG.md) and any instructions for
   upgrading generated projects. Merge the release branch into `dev`
   and open a pull request from `dev` to `main`.
2. Check the [evaluation results](evaluation.md), packaging and both
   Windows jobs on the pull request. After merging, tag the reviewed
   commit on `main` and push that tag.
3. Once the **tag run** passes, download its `kubiad-cli-*` artifact.
   Unpack it and verify all six archives next to `SHA256SUMS`.
   Use `shasum -a 256 -c SHA256SUMS` on macOS or `sha256sum -c SHA256SUMS`
   on Linux.
4. Extract the archive for your platform. Run `./kubiad version` on
   Linux or macOS, or `.\kubiad.exe version` on Windows, and confirm
   that it prints the tag.
5. Create the GitHub release for that tag. Use the matching changelog
   entry as the release notes. Attach the four `.tar.gz` files, both
   `.zip` files and `SHA256SUMS`. The workflow only uploads the Actions
   artifact.
