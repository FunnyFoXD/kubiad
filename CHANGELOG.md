# Changelog

## Unreleased

- Add Windows x64 and ARM64 CLI archives. Each ZIP contains `kubiad.exe`
  and `LICENSE`. Both archives share `SHA256SUMS` with the Linux and macOS
  builds.

## v0.1.1

### Generated operators

- A controller now checks the owner's UID before updating an existing
  Deployment or Service. If the object has no controller or belongs to
  another instance, the controller returns an error and leaves it alone.
  This also protects resources left by an earlier instance with the same name.
- Once Kubernetes marks the primary resource for deletion, the controller
  stops creating or updating its children.
- The controller checks for an empty image, negative replicas and ports
  outside `1..65535` before writing either child. A bad Service port can
  no longer leave a newly created Deployment behind.
- Reconciliation preserves injected sidecars and container defaults.
  Stable resources no longer receive updates just to reset API defaults.
- Projects without status fields omit the CRD status subresource, printer
  columns and the RBAC rule for `/status`.

### Compiler and manifests

- `kubiad check` rejects strings used as keywords, invalid UTF-8 and
  malformed API group, version or kind names. The parser and the IR
  validator share field and resource name checks.
- The generator turns names such as `web_api` into `web-api` and shortens
  long names. It quotes YAML identifiers such as `on` and `yes` and reports
  string defaults that Kustomize cannot preserve.
- Sample manifests use `spec: {}` when no fields are required. Required
  integers in samples respect the declared range.

### Upgrading from v0.1.0

Run `kubiad check` on your source, then run `kubiad build` with the same
`--module` and a fresh `--output` directory. Review the generated files,
rebuild the controller image and deploy it with the updated manifests.
Installing the new CLI alone leaves running controllers unchanged.

If a Deployment or Service already exists under the expected name,
check its `metadata.ownerReferences`. The entry with `controller: true`
must have the same `uid` as the current custom resource.

## v0.1.0

### Compiler

- Define a custom resource, one Deployment and an optional ClusterIP Service
  in a `.kbi` file. Use `kubiad check` to validate the program and
  `kubiad build` to generate a standalone Go module.
- Catch unknown references, incompatible types, invalid defaults and
  incomplete status assignments. Diagnostics show the source location and
  highlight the expression that failed.
- Check the origin of values used in resource definitions. For example,
  the compiler rejects a Deployment's observed ready count as a replica target.
- Inspect the installed compiler with `kubiad version` or `kubiad --version`.

### Generated operators

- Generate formatted Go sources, a CRD, RBAC rules, Kustomize manifests
  and a Dockerfile. The project includes the module dependencies and
  checksums needed for `go build ./...`.
- Evaluate status rules in source order. The first matching `when` selects
  the assignments. Unchanged status is skipped.
- Watch owned resources and reconcile them after changes or deletion.
  Controller logs identify the custom resource and report persisted changes.

### Examples and tests

- Include worker and web examples with matching Kubebuilder implementations.
- Check generated projects against snapshots and compile them with read-only
  module metadata. Exercise the controllers against a test API server and
  in disposable kind clusters.
