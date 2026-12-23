# Run WorkerApplication in kind

This example starts with [worker-application.kbi](../examples/worker-application.kbi)
and ends with a controller running in a local Kubernetes cluster. You will
scale a worker to three replicas, delete its Deployment and check that the
controller creates another Deployment with a new UID.

Use Go 1.26.1 or later, Docker, kind and kubectl. Start Docker and run
`kind get clusters`. If a cluster named `kubiad-demo` already exists, choose
a different name throughout. Stop if cluster creation fails.

## Generate and install the operator

From the repository root, create a temporary directory. In fish, use

```fish
set -gx DEMO_DIR (mktemp -d)
```

In bash or zsh, use

```sh
export DEMO_DIR="$(mktemp -d)"
```

Run the remaining commands in the same shell.

```sh
go run ./cmd/kubiad check examples/worker-application.kbi
go run ./cmd/kubiad build examples/worker-application.kbi --output "$DEMO_DIR/worker" --module example.test/workerapplication
docker build -t kubiad-worker:demo "$DEMO_DIR/worker"
kind create cluster --name kubiad-demo --image kindest/node:v1.35.0 --kubeconfig "$DEMO_DIR/kubeconfig" --wait 180s
kind load docker-image --name kubiad-demo kubiad-worker:demo
```

The generated manager manifest uses `controller:latest`. Create a Kustomize
overlay in the temporary directory to select the image loaded into kind
before the first Pod starts. The generated project stays unchanged.

```sh
printf '%s\n' 'apiVersion: kustomize.config.k8s.io/v1beta1' 'kind: Kustomization' \
    'resources: [worker/config/default]' 'images:' '  - name: controller' \
    '    newName: kubiad-worker' '    newTag: demo' > "$DEMO_DIR/kustomization.yaml"
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" apply -k "$DEMO_DIR"
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" wait --for=condition=Established crd/workerapplications.apps.kubiad.dev --timeout=60s
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-system rollout status deployment/kubiad-controller-manager --timeout=120s
```

## Create a worker

The [sample object](../examples/demo/worker-application.yaml) omits
`spec.replicas`. The CRD supplies the default of one. The worker runs
`registry.k8s.io/pause:3.10`, a long-lived test container. The node needs
network access if the image is not cached.

```sh
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" create namespace kubiad-demo
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo apply -f examples/demo/worker-application.yaml
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo wait --for=jsonpath='{.status.phase}'=Ready workerapplication/demo --timeout=120s
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo get workerapplications,deployments,pods
```

## Scale the worker and test recovery

Change the custom resource. The controller updates `demo-worker` and
reports the number of ready replicas on the custom resource.

```sh
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo patch workerapplication demo --type=merge -p '{"spec":{"replicas":3}}'
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo wait --for=jsonpath='{.status.readyReplicas}'=3 workerapplication/demo --timeout=120s
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo get deployment demo-worker -o custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.readyReplicas
```

Keep the custom resource and delete the Deployment. Compare the UID in the
previous output with the UID below. The operator owns the Deployment.
Kubernetes manages the ReplicaSets and Pods.

```sh
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo delete deployment demo-worker --wait=true
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo wait --for=create deployment/demo-worker --timeout=60s
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo rollout status deployment/demo-worker --timeout=120s
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-demo get deployment demo-worker -o custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.readyReplicas
kubectl --kubeconfig "$DEMO_DIR/kubeconfig" -n kubiad-system logs deployment/kubiad-controller-manager --tail=20
```

The replacement should have a different UID and three ready replicas.
For the same test across all three examples, see the [kind suite](kind-tests.md).

## Remove the demo cluster

```sh
kind delete cluster --name kubiad-demo --kubeconfig "$DEMO_DIR/kubeconfig"
```
