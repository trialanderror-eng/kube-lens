package drift

import (
	"context"
	"fmt"
	"io"

	"github.com/fatih/color"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	"github.com/olujuwondare/kube-lens/pkg/output"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Finding represents a single configuration drift between a pod and its owner spec.
type Finding struct {
	Namespace string
	Pod       string
	Owner     string
	Container string
	Field     string
	Expected  string
	Actual    string
}

// OwnerKey identifies a workload owner.
type OwnerKey struct {
	Namespace string
	Name      string
	Kind      string
}

// Run detects configuration drift and writes results to w.
func Run(ctx context.Context, client *kube.Client, namespace string, w io.Writer) error {
	output.PrintHeader(w, "Configuration Drift Detection")

	findings, err := Detect(ctx, client, namespace)
	if err != nil {
		return err
	}

	if len(findings) == 0 {
		color.New(color.FgGreen).Fprintln(w, "  No configuration drift detected.")
		return nil
	}

	color.New(color.FgRed).Fprintf(w, "  Found %d drift(s):\n\n", len(findings))

	table := output.NewTable(w, "NAMESPACE", "POD", "OWNER", "CONTAINER", "FIELD", "EXPECTED", "ACTUAL")
	for _, f := range findings {
		table.AddRow(f.Namespace, f.Pod, f.Owner, f.Container, f.Field, f.Expected, f.Actual)
	}
	table.Render()

	return nil
}

// Detect finds all configuration drift in the given namespace.
func Detect(ctx context.Context, client *kube.Client, namespace string) ([]Finding, error) {
	pods, err := client.Clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing pods: %w", err)
	}

	deployments, err := client.Clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing deployments: %w", err)
	}

	statefulsets, err := client.Clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing statefulsets: %w", err)
	}

	ownerSpecs := BuildOwnerSpecMap(deployments.Items, statefulsets.Items)

	var findings []Finding
	for _, pod := range pods.Items {
		findings = append(findings, DetectPodDrift(pod, ownerSpecs)...)
	}

	return findings, nil
}

// BuildOwnerSpecMap creates a map of owner keys to their expected container specs.
func BuildOwnerSpecMap(deployments []appsv1.Deployment, statefulsets []appsv1.StatefulSet) map[OwnerKey][]corev1.Container {
	specs := make(map[OwnerKey][]corev1.Container)

	for _, d := range deployments {
		key := OwnerKey{Namespace: d.Namespace, Name: d.Name, Kind: "Deployment"}
		specs[key] = d.Spec.Template.Spec.Containers
	}
	for _, s := range statefulsets {
		key := OwnerKey{Namespace: s.Namespace, Name: s.Name, Kind: "StatefulSet"}
		specs[key] = s.Spec.Template.Spec.Containers
	}

	return specs
}

// DetectPodDrift checks a single pod against its owner spec for drift.
func DetectPodDrift(pod corev1.Pod, ownerSpecs map[OwnerKey][]corev1.Container) []Finding {
	var findings []Finding

	for _, ref := range pod.OwnerReferences {
		if ref.Kind != "ReplicaSet" && ref.Kind != "StatefulSet" {
			continue
		}

		var key OwnerKey
		if ref.Kind == "StatefulSet" {
			key = OwnerKey{Namespace: pod.Namespace, Name: ref.Name, Kind: "StatefulSet"}
		} else {
			deployName := ExtractDeploymentName(ref.Name)
			key = OwnerKey{Namespace: pod.Namespace, Name: deployName, Kind: "Deployment"}
		}

		expectedContainers, ok := ownerSpecs[key]
		if !ok {
			continue
		}

		expectedMap := make(map[string]corev1.Container)
		for _, c := range expectedContainers {
			expectedMap[c.Name] = c
		}

		for _, actual := range pod.Spec.Containers {
			expected, ok := expectedMap[actual.Name]
			if !ok {
				continue
			}

			ownerLabel := fmt.Sprintf("%s/%s", key.Kind, key.Name)

			if actual.Image != expected.Image {
				findings = append(findings, Finding{
					Namespace: pod.Namespace,
					Pod:       pod.Name,
					Owner:     ownerLabel,
					Container: actual.Name,
					Field:     "image",
					Expected:  expected.Image,
					Actual:    actual.Image,
				})
			}

			expectedEnvMap := make(map[string]string)
			for _, e := range expected.Env {
				expectedEnvMap[e.Name] = e.Value
			}
			for _, e := range actual.Env {
				if expectedVal, exists := expectedEnvMap[e.Name]; exists {
					if e.Value != expectedVal {
						findings = append(findings, Finding{
							Namespace: pod.Namespace,
							Pod:       pod.Name,
							Owner:     ownerLabel,
							Container: actual.Name,
							Field:     fmt.Sprintf("env.%s", e.Name),
							Expected:  expectedVal,
							Actual:    e.Value,
						})
					}
				}
			}
		}
	}

	return findings
}

// ExtractDeploymentName strips the ReplicaSet hash suffix to derive the parent Deployment name.
func ExtractDeploymentName(rsName string) string {
	for i := len(rsName) - 1; i >= 0; i-- {
		if rsName[i] == '-' {
			return rsName[:i]
		}
	}
	return rsName
}
