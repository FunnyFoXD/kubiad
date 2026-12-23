package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"reflect"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Reconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *Reconciler) Reconcile(ctx context.Context, request ctrl.Request) (ctrl.Result, error) {
	logger := ctrl.LoggerFrom(ctx).WithValues(
		"resourceKind", "ScalableWebApplication", "resourceNamespace", request.Namespace, "resourceName", request.Name,
	)
	ctx = ctrl.LoggerInto(ctx, logger)
	application := object()
	if err := r.Get(ctx, request.NamespacedName, application); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, fmt.Errorf("read primary resource: %w", err)
	}
	if !application.GetDeletionTimestamp().IsZero() {
		return ctrl.Result{}, nil
	}

	image, err := requiredString(application, "image")
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("resolve deployment image: %w", err)
	}
	if image == "" {
		return ctrl.Result{}, fmt.Errorf("deployment image must not be empty")
	}
	replicas, err := int32Value(application, "replicas", 1)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("resolve deployment replicas: %w", err)
	}
	if replicas < 0 {
		return ctrl.Result{}, fmt.Errorf("deployment replicas cannot be negative")
	}
	containerPort, err := requiredInt32(application, "port")
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("resolve deployment containerPort: %w", err)
	}
	if len(validation.IsValidPortNum(int(containerPort))) != 0 {
		return ctrl.Result{}, fmt.Errorf("deployment containerPort must be in 1..65535")
	}
	servicePort, err := requiredInt32(application, "port")
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("resolve Service port: %w", err)
	}
	if len(validation.IsValidPortNum(int(servicePort))) != 0 {
		return ctrl.Result{}, fmt.Errorf("Service port must be in 1..65535")
	}
	serviceTargetPort, err := requiredInt32(application, "port")
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("resolve Service targetPort: %w", err)
	}
	if len(validation.IsValidPortNum(int(serviceTargetPort))) != 0 {
		return ctrl.Result{}, fmt.Errorf("Service targetPort must be in 1..65535")
	}

	labels := map[string]string{
		"kubiad.dev/instance": instanceLabel(application.GetName()),
		"kubiad.dev/resource": "application",
	}
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      validName(application.GetName()+"-application", validation.IsDNS1123Subdomain),
			Namespace: application.GetNamespace(),
		},
	}
	var deploymentVersion string
	deploymentOperation, err := controllerutil.CreateOrUpdate(ctx, r.Client, deployment, func() error {
		deploymentVersion = deployment.ResourceVersion
		if err := r.setChildOwner(application, deployment); err != nil {
			return err
		}
		deployment.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
		deployment.Spec.Replicas = &replicas
		deployment.Spec.Template.ObjectMeta.Labels = labels
		container := managedContainer(&deployment.Spec.Template.Spec, "application")
		container.Image = image
		container.Ports = []corev1.ContainerPort{{Name: "application", ContainerPort: containerPort, Protocol: corev1.ProtocolTCP}}
		return nil
	})
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reconcile Deployment %s: %w", deployment.Name, err)
	}
	if resourceChanged(deploymentOperation, deploymentVersion, deployment.ResourceVersion) {
		logger.Info("Deployment reconciled", "deployment", deployment.Name, "operation", deploymentOperation, "desiredReplicas", replicas)
	}

	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      validName(application.GetName()+"-application-service", validation.IsDNS1035Label),
			Namespace: application.GetNamespace(),
		},
	}
	var serviceVersion string
	serviceOperation, err := controllerutil.CreateOrUpdate(ctx, r.Client, service, func() error {
		serviceVersion = service.ResourceVersion
		if err := r.setChildOwner(application, service); err != nil {
			return err
		}
		service.Spec.Type = corev1.ServiceTypeClusterIP
		service.Spec.Selector = labels
		service.Spec.Ports = []corev1.ServicePort{{
			Name:       "application-service",
			Port:       servicePort,
			Protocol:   corev1.ProtocolTCP,
			TargetPort: intstr.FromInt32(serviceTargetPort),
		}}
		return nil
	})
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reconcile Service %s: %w", service.Name, err)
	}
	if resourceChanged(serviceOperation, serviceVersion, service.ResourceVersion) {
		logger.Info("Service reconciled", "service", service.Name, "operation", serviceOperation, "port", servicePort, "targetPort", serviceTargetPort)
	}

	if err := r.updateStatus(ctx, application, deployment, replicas); err != nil {
		return ctrl.Result{}, fmt.Errorf("reconcile status: %w", err)
	}
	return ctrl.Result{}, nil
}

// validName preserves existing names when they meet the destination's Kubernetes rules
func validName(name string, validate func(string) []string) string {
	if len(validate(name)) == 0 {
		return name
	}
	digest := sha256.Sum256([]byte(name))
	return fmt.Sprintf("kubiad-%x", digest[:16])
}

// instanceLabel uses a separator that cannot occur in a resource name
func instanceLabel(name string) string {
	if len(name) <= 63 {
		return name
	}
	digest := sha256.Sum256([]byte(name))
	return fmt.Sprintf("kubiad_%x", digest[:16])
}

// managedContainer keeps API defaults and leaves injected sidecars in place
func managedContainer(pod *corev1.PodSpec, name string) *corev1.Container {
	for i := range pod.Containers {
		if pod.Containers[i].Name == name {
			return &pod.Containers[i]
		}
	}
	pod.Containers = append(pod.Containers, corev1.Container{Name: name})
	return &pod.Containers[len(pod.Containers)-1]
}

// setChildOwner rejects existing objects that do not belong to this instance
func (r *Reconciler) setChildOwner(application *unstructured.Unstructured, child client.Object) error {
	if child.GetResourceVersion() != "" && !metav1.IsControlledBy(child, application) {
		return fmt.Errorf("existing object is not controlled by %s %s (UID %s)", application.GetKind(), application.GetName(), application.GetUID())
	}
	return controllerutil.SetControllerReference(application, child, r.Scheme)
}

func (r *Reconciler) updateStatus(ctx context.Context, application *unstructured.Unstructured, deployment *appsv1.Deployment, desiredReplicas int32) error {
	status, err := evaluateStatus(application, deployment, desiredReplicas)
	if err != nil {
		return err
	}
	if len(status) == 0 {
		return nil
	}
	current, found, err := unstructured.NestedMap(application.Object, "status")
	if err != nil {
		return err
	}
	if !found {
		current = map[string]any{}
	}
	updated := make(map[string]any, len(current)+len(status))
	for key, value := range current {
		updated[key] = value
	}
	for key, value := range status {
		updated[key] = value
	}
	if found && reflect.DeepEqual(current, updated) {
		return nil
	}
	if err := unstructured.SetNestedMap(application.Object, updated, "status"); err != nil {
		return err
	}
	if err := r.Status().Update(ctx, application); err != nil {
		return fmt.Errorf("write status: %w", err)
	}
	ctrl.LoggerFrom(ctx).Info("Status updated", "fields", len(status), "desiredReplicas", desiredReplicas, "readyReplicas", deployment.Status.ReadyReplicas)
	return nil
}

// resourceChanged reports changes persisted by the API server
func resourceChanged(operation controllerutil.OperationResult, before, after string) bool {
	return operation == controllerutil.OperationResultCreated || (operation == controllerutil.OperationResultUpdated && before != after)
}

func (r *Reconciler) SetupWithManager(manager ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(manager).For(object()).Owns(&appsv1.Deployment{}).Owns(&corev1.Service{}).Complete(r)
}

func evaluateStatus(application *unstructured.Unstructured, deployment *appsv1.Deployment, desiredReplicas int32) (map[string]any, error) {
	status := map[string]any{}
	condition0, err := deploymentReady(deployment, desiredReplicas)
	if err != nil {
		return nil, fmt.Errorf("when 1: %w", err)
	}
	if condition0 {
		statusValue0, err := func() (string, error) { return "Ready", nil }()
		if err != nil {
			return nil, fmt.Errorf("status.phase: %w", err)
		}
		status["phase"] = statusValue0
		statusValue1, err := func() (int32, error) { return deployment.Status.ReadyReplicas, nil }()
		if err != nil {
			return nil, fmt.Errorf("status.readyReplicas: %w", err)
		}
		status["readyReplicas"] = int64(statusValue1)
		return status, nil
	}
	statusValue0, err := func() (string, error) { return "Progressing", nil }()
	if err != nil {
		return nil, fmt.Errorf("status.phase: %w", err)
	}
	status["phase"] = statusValue0
	statusValue1, err := func() (int32, error) { return deployment.Status.ReadyReplicas, nil }()
	if err != nil {
		return nil, fmt.Errorf("status.readyReplicas: %w", err)
	}
	status["readyReplicas"] = int64(statusValue1)
	return status, nil
}

func requiredString(application *unstructured.Unstructured, field string) (string, error) {
	value, found, err := unstructured.NestedString(application.Object, "spec", field)
	if err != nil {
		return "", err
	}
	if !found || value == "" {
		return "", fmt.Errorf("spec.%s is required", field)
	}
	return value, nil
}

func stringValue(application *unstructured.Unstructured, field string, fallback string) (string, error) {
	value, found, err := unstructured.NestedString(application.Object, "spec", field)
	if err != nil {
		return "", err
	}
	if !found {
		return fallback, nil
	}
	return value, nil
}

func requiredInt32(application *unstructured.Unstructured, field string) (int32, error) {
	value, found, err := unstructured.NestedInt64(application.Object, "spec", field)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, fmt.Errorf("spec.%s is required", field)
	}
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, fmt.Errorf("spec.%s is outside int32 range", field)
	}
	return int32(value), nil
}

func int32Value(application *unstructured.Unstructured, field string, fallback int32) (int32, error) {
	value, found, err := unstructured.NestedInt64(application.Object, "spec", field)
	if err != nil {
		return 0, err
	}
	if !found {
		return fallback, nil
	}
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, fmt.Errorf("spec.%s is outside int32 range", field)
	}
	return int32(value), nil
}

func requiredBool(application *unstructured.Unstructured, field string) (bool, error) {
	value, found, err := unstructured.NestedBool(application.Object, "spec", field)
	if err != nil {
		return false, err
	}
	if !found {
		return false, fmt.Errorf("spec.%s is required", field)
	}
	return value, nil
}

func boolValue(application *unstructured.Unstructured, field string, fallback bool) (bool, error) {
	value, found, err := unstructured.NestedBool(application.Object, "spec", field)
	if err != nil {
		return false, err
	}
	if !found {
		return fallback, nil
	}
	return value, nil
}

func deploymentReady(deployment *appsv1.Deployment, desiredReplicas int32) (bool, error) {
	phase, _ := EvaluateStatus(DeploymentStatus{
		Deleting:           !deployment.DeletionTimestamp.IsZero(),
		Generation:         deployment.Generation,
		ObservedGeneration: deployment.Status.ObservedGeneration,
		UpdatedReplicas:    deployment.Status.UpdatedReplicas,
		Replicas:           deployment.Status.Replicas,
		AvailableReplicas:  deployment.Status.AvailableReplicas,
		ReadyReplicas:      deployment.Status.ReadyReplicas,
	}, desiredReplicas)
	return phase == "Ready", nil
}

func object() *unstructured.Unstructured {
	resource := &unstructured.Unstructured{}
	resource.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "apps.kubiad.dev",
		Version: "v1alpha1",
		Kind:    "ScalableWebApplication",
	})
	return resource
}
