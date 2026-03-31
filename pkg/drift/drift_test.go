package drift

import (
	"bytes"
	"context"
	"testing"

	"github.com/fatih/color"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"
)

func init() {
	color.NoColor = true
}

func TestExtractDeploymentName(t *testing.T) {
	tests := []struct {
		rsName string
		want   string
	}{
		{"api-server-7f8d9c6b5", "api-server"},
		{"my-app-abc123", "my-app"},
		{"single", "single"},
		{"a-b-c-d", "a-b-c"},
	}

	for _, tt := range tests {
		got := ExtractDeploymentName(tt.rsName)
		if got != tt.want {
			t.Errorf("ExtractDeploymentName(%q) = %q, want %q", tt.rsName, got, tt.want)
		}
	}
}

func TestBuildOwnerSpecMap(t *testing.T) {
	deployments := []appsv1.Deployment{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
			Spec: appsv1.DeploymentSpec{
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{Name: "web", Image: "nginx:1.25"},
						},
					},
				},
			},
		},
	}

	statefulsets := []appsv1.StatefulSet{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "default"},
			Spec: appsv1.StatefulSetSpec{
				Template: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{Name: "postgres", Image: "postgres:16"},
						},
					},
				},
			},
		},
	}

	specs := BuildOwnerSpecMap(deployments, statefulsets)

	deployKey := OwnerKey{Namespace: "default", Name: "web", Kind: "Deployment"}
	if containers, ok := specs[deployKey]; !ok {
		t.Error("expected deployment key in map")
	} else if containers[0].Image != "nginx:1.25" {
		t.Errorf("expected nginx:1.25, got %s", containers[0].Image)
	}

	ssKey := OwnerKey{Namespace: "default", Name: "db", Kind: "StatefulSet"}
	if containers, ok := specs[ssKey]; !ok {
		t.Error("expected statefulset key in map")
	} else if containers[0].Image != "postgres:16" {
		t.Errorf("expected postgres:16, got %s", containers[0].Image)
	}
}

func TestDetectPodDrift_ImageMismatch(t *testing.T) {
	ownerSpecs := map[OwnerKey][]corev1.Container{
		{Namespace: "default", Name: "api", Kind: "Deployment"}: {
			{Name: "api", Image: "api:v2.0"},
		},
	}

	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "api-abc12-xyz", Namespace: "default"},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{Name: "api", Image: "api:v1.9"},
			},
		},
	}
	pod.OwnerReferences = []metav1.OwnerReference{
		{Kind: "ReplicaSet", Name: "api-abc12"},
	}

	findings := DetectPodDrift(pod, ownerSpecs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].Field != "image" {
		t.Errorf("expected field 'image', got %q", findings[0].Field)
	}
	if findings[0].Expected != "api:v2.0" {
		t.Errorf("expected 'api:v2.0', got %q", findings[0].Expected)
	}
	if findings[0].Actual != "api:v1.9" {
		t.Errorf("expected 'api:v1.9', got %q", findings[0].Actual)
	}
}

func TestDetectPodDrift_EnvMismatch(t *testing.T) {
	ownerSpecs := map[OwnerKey][]corev1.Container{
		{Namespace: "default", Name: "api", Kind: "Deployment"}: {
			{
				Name:  "api",
				Image: "api:v2.0",
				Env:   []corev1.EnvVar{{Name: "LOG_LEVEL", Value: "info"}},
			},
		},
	}

	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "api-abc12-xyz", Namespace: "default"},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:  "api",
					Image: "api:v2.0",
					Env:   []corev1.EnvVar{{Name: "LOG_LEVEL", Value: "debug"}},
				},
			},
		},
	}
	pod.OwnerReferences = []metav1.OwnerReference{
		{Kind: "ReplicaSet", Name: "api-abc12"},
	}

	findings := DetectPodDrift(pod, ownerSpecs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].Field != "env.LOG_LEVEL" {
		t.Errorf("expected field 'env.LOG_LEVEL', got %q", findings[0].Field)
	}
}

func TestDetectPodDrift_NoDrift(t *testing.T) {
	ownerSpecs := map[OwnerKey][]corev1.Container{
		{Namespace: "default", Name: "api", Kind: "Deployment"}: {
			{Name: "api", Image: "api:v2.0"},
		},
	}

	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "api-abc12-xyz", Namespace: "default"},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{Name: "api", Image: "api:v2.0"},
			},
		},
	}
	pod.OwnerReferences = []metav1.OwnerReference{
		{Kind: "ReplicaSet", Name: "api-abc12"},
	}

	findings := DetectPodDrift(pod, ownerSpecs)
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %d", len(findings))
	}
}

func TestDetectPodDrift_StatefulSet(t *testing.T) {
	ownerSpecs := map[OwnerKey][]corev1.Container{
		{Namespace: "default", Name: "db", Kind: "StatefulSet"}: {
			{Name: "postgres", Image: "postgres:16"},
		},
	}

	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "db-0", Namespace: "default"},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{Name: "postgres", Image: "postgres:15"},
			},
		},
	}
	pod.OwnerReferences = []metav1.OwnerReference{
		{Kind: "StatefulSet", Name: "db"},
	}

	findings := DetectPodDrift(pod, ownerSpecs)
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if findings[0].Owner != "StatefulSet/db" {
		t.Errorf("expected owner 'StatefulSet/db', got %q", findings[0].Owner)
	}
}

func TestDetect_Integration(t *testing.T) {
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "default"},
		Spec: appsv1.DeploymentSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{Name: "api", Image: "api:v2.0"},
					},
				},
			},
		},
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "api-abc12-xyz",
			Namespace: "default",
			OwnerReferences: []metav1.OwnerReference{
				{Kind: "ReplicaSet", Name: "api-abc12"},
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{Name: "api", Image: "api:v1.9"},
			},
		},
	}

	clientset := fake.NewSimpleClientset(deployment, pod)
	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	findings, err := Detect(context.Background(), client, "default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
}

func TestRun_NoDrift(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := Run(context.Background(), client, "", &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("No configuration drift detected")) {
		t.Error("expected no drift message in output")
	}
}
