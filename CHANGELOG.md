# Changelog

## Unreleased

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
