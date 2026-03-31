package idle

import (
	"bytes"
	"context"
	"testing"

	"github.com/fatih/color"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"
)

func init() {
	color.NoColor = true
}

func TestFindEmptyNamespaces(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "default"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "staging"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "production"}},
		// Add a pod only in production
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "app-1", Namespace: "production"},
			Status:     corev1.PodStatus{Phase: corev1.PodRunning},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := FindEmptyNamespaces(context.Background(), client, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := buf.String()
	// staging should be flagged as empty (default is a system namespace, skipped)
	if !bytes.Contains([]byte(out), []byte("staging")) {
		t.Error("expected staging in empty namespaces output")
	}
}

func TestFindEmptyNamespaces_AllSystemOnly(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "default"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kube-system"}},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := FindEmptyNamespaces(context.Background(), client, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("No empty namespaces found")) {
		t.Error("expected no empty namespaces message")
	}
}

func TestFindOverprovisionedPods(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "wasteful-pod", Namespace: "default"},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{
						Name: "app",
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceCPU: resource.MustParse("10m"),
							},
							Limits: corev1.ResourceList{
								corev1.ResourceCPU: resource.MustParse("2000m"),
							},
						},
					},
				},
			},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := FindOverprovisionedPods(context.Background(), client, "", &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("wasteful-pod")) {
		t.Error("expected wasteful-pod in overprovisioned output")
	}
}

func TestFindOverprovisionedPods_None(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "good-pod", Namespace: "default"},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{
						Name: "app",
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceCPU: resource.MustParse("500m"),
							},
							Limits: corev1.ResourceList{
								corev1.ResourceCPU: resource.MustParse("1000m"),
							},
						},
					},
				},
			},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := FindOverprovisionedPods(context.Background(), client, "", &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("No overprovisioned pods found")) {
		t.Error("expected no overprovisioned pods message")
	}
}

func TestReferencedConfigMaps(t *testing.T) {
	pods := []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-1", Namespace: "default"},
			Spec: corev1.PodSpec{
				Volumes: []corev1.Volume{
					{
						Name:         "config",
						VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "app-config"}}},
					},
				},
				Containers: []corev1.Container{
					{
						Name: "app",
						EnvFrom: []corev1.EnvFromSource{
							{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "env-config"}}},
						},
					},
				},
			},
		},
	}

	refs := ReferencedConfigMaps(pods)
	if !refs["default/app-config"] {
		t.Error("expected app-config to be referenced")
	}
	if !refs["default/env-config"] {
		t.Error("expected env-config to be referenced")
	}
	if refs["default/orphan"] {
		t.Error("expected orphan to not be referenced")
	}
}

func TestReferencedSecrets(t *testing.T) {
	pods := []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-1", Namespace: "default"},
			Spec: corev1.PodSpec{
				Volumes: []corev1.Volume{
					{
						Name:         "tls",
						VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "tls-cert"}},
					},
				},
				ImagePullSecrets: []corev1.LocalObjectReference{{Name: "registry-creds"}},
				Containers: []corev1.Container{
					{
						Name: "app",
						EnvFrom: []corev1.EnvFromSource{
							{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "db-creds"}}},
						},
					},
				},
			},
		},
	}

	refs := ReferencedSecrets(pods)
	if !refs["default/tls-cert"] {
		t.Error("expected tls-cert to be referenced")
	}
	if !refs["default/registry-creds"] {
		t.Error("expected registry-creds to be referenced")
	}
	if !refs["default/db-creds"] {
		t.Error("expected db-creds to be referenced")
	}
}

func TestFindOrphanedConfigMaps(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "orphan-cm", Namespace: "default"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "used-cm", Namespace: "default"}},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-1", Namespace: "default"},
			Spec: corev1.PodSpec{
				Volumes: []corev1.Volume{
					{
						Name:         "config",
						VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "used-cm"}}},
					},
				},
				Containers: []corev1.Container{{Name: "app", Image: "app:latest"}},
			},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := FindOrphanedConfigMaps(context.Background(), client, "", &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := buf.String()
	if !bytes.Contains([]byte(out), []byte("orphan-cm")) {
		t.Error("expected orphan-cm in orphaned output")
	}
}

func TestFindOrphanedSecrets(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "orphan-secret", Namespace: "default"},
			Type:       corev1.SecretTypeOpaque,
		},
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "used-secret", Namespace: "default"},
			Type:       corev1.SecretTypeOpaque,
		},
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "sa-token", Namespace: "default"},
			Type:       corev1.SecretTypeServiceAccountToken,
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-1", Namespace: "default"},
			Spec: corev1.PodSpec{
				Volumes: []corev1.Volume{
					{
						Name:         "secret",
						VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "used-secret"}},
					},
				},
				Containers: []corev1.Container{{Name: "app", Image: "app:latest"}},
			},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := FindOrphanedSecrets(context.Background(), client, "", &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := buf.String()
	if !bytes.Contains([]byte(out), []byte("orphan-secret")) {
		t.Error("expected orphan-secret in output")
	}
	// SA tokens should be filtered
	if bytes.Contains([]byte(out), []byte("sa-token")) {
		t.Error("did not expect sa-token in output")
	}
}
