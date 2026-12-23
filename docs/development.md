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

The generator [embeds](https://pkg.go.dev/embed) a module template and
checksums from [templates](../internal/generator/templates). Only the module
path varies. All supported resource combinations share the same direct
dependencies. [go/format](https://pkg.go.dev/go/format) formats the Go
files in memory before Kubiad creates the output directory.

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
the compiler for Linux and macOS on amd64 and arm64. It runs on pull
requests into `main` and on pushes of `v*` tags. Once the workflow is on
the default branch, you can also [start it manually](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).

Each archive contains `kubiad` and `LICENSE`. Download the `kubiad-cli-*`
artifact from the workflow run to get all four archives and `SHA256SUMS`.
Publishing a GitHub release is a separate step.

A branch build uses `dev`. A build from a `v*` tag uses the tag as its
version. To check a candidate locally, build the CLI with the same linker
variable and confirm what it prints.

```sh
go build -trimpath -ldflags '-X main.version=dev' -o bin/kubiad ./cmd/kubiad
./bin/kubiad version
```

After downloading and unpacking the Actions artifact, run
`shasum -a 256 -c SHA256SUMS` on macOS or `sha256sum -c SHA256SUMS` on Linux
in the directory containing the archives. Check the version on the target
platform before attaching the archives to a release.
