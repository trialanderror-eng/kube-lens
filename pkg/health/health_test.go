package health

import (
	"bytes"
	"context"
	"testing"
	"time"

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

func TestNodeStatus(t *testing.T) {
	readyNode := corev1.Node{
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			},
		},
	}
	if got := NodeStatus(readyNode); got != "Ready" {
		t.Errorf("expected Ready, got %s", got)
	}

	notReadyNode := corev1.Node{
		Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeReady, Status: corev1.ConditionFalse},
			},
		},
	}
	if got := NodeStatus(notReadyNode); got != "NotReady" {
		t.Errorf("expected NotReady, got %s", got)
	}

	noCondNode := corev1.Node{}
	if got := NodeStatus(noCondNode); got != "NotReady" {
		t.Errorf("expected NotReady for empty conditions, got %s", got)
	}
}

func TestNodeRoles(t *testing.T) {
	tests := []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{"control-plane", map[string]string{"node-role.kubernetes.io/control-plane": ""}, "control-plane"},
		{"worker", map[string]string{"node-role.kubernetes.io/worker": ""}, "worker"},
		{"no role", map[string]string{"app": "test"}, "<none>"},
		{"master", map[string]string{"node-role.kubernetes.io/master": ""}, "control-plane"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := corev1.Node{ObjectMeta: metav1.ObjectMeta{Labels: tt.labels}}
			got := NodeRoles(node)
			if got != tt.want {
				t.Errorf("NodeRoles() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCountPodPhases(t *testing.T) {
	pods := []corev1.Pod{
		{Status: corev1.PodStatus{Phase: corev1.PodRunning}},
		{Status: corev1.PodStatus{Phase: corev1.PodRunning}},
		{Status: corev1.PodStatus{Phase: corev1.PodPending}},
		{Status: corev1.PodStatus{Phase: corev1.PodFailed}},
		{Status: corev1.PodStatus{Phase: corev1.PodSucceeded}},
	}

	counts := CountPodPhases(pods)
	if counts["Running"] != 2 {
		t.Errorf("expected 2 running, got %d", counts["Running"])
	}
	if counts["Pending"] != 1 {
		t.Errorf("expected 1 pending, got %d", counts["Pending"])
	}
	if counts["Failed"] != 1 {
		t.Errorf("expected 1 failed, got %d", counts["Failed"])
	}
	if counts["Succeeded"] != 1 {
		t.Errorf("expected 1 succeeded, got %d", counts["Succeeded"])
	}
}

func TestNodeHealth(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "node-1",
				CreationTimestamp: metav1.NewTime(time.Now().Add(-48 * time.Hour)),
				Labels:            map[string]string{"node-role.kubernetes.io/worker": ""},
			},
			Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{
					{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
				},
				NodeInfo: corev1.NodeSystemInfo{KubeletVersion: "v1.29.0"},
			},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := NodeHealth(context.Background(), client, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := buf.String()
	if !contains(out, "node-1") {
		t.Error("expected node-1 in output")
	}
	if !contains(out, "Ready") {
		t.Error("expected Ready status in output")
	}
}

func TestPodSummary(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-1", Namespace: "default"},
			Status:     corev1.PodStatus{Phase: corev1.PodRunning},
		},
		&corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "pod-2", Namespace: "default"},
			Status:     corev1.PodStatus{Phase: corev1.PodPending},
		},
	)

	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := PodSummary(context.Background(), client, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := buf.String()
	if !contains(out, "Total Pods: 2") {
		t.Error("expected Total Pods: 2 in output")
	}
}

func TestResourceUtilizationNoMetrics(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "node-1"},
			Status: corev1.NodeStatus{
				Allocatable: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("4"),
					corev1.ResourceMemory: resource.MustParse("8Gi"),
				},
			},
		},
	)

	// Metrics fake won't have any NodeMetrics, so the List call returns empty
	// The fake metrics client returns an empty list, not an error, so it shows the metrics table
	client := kube.NewClientFromInterfaces(clientset, metricsfake.NewSimpleClientset())

	var buf bytes.Buffer
	err := ResourceUtilization(context.Background(), client, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestColorPct(t *testing.T) {
	// Just verify it doesn't panic and returns a string
	if got := ColorPct(90.0); got == "" {
		t.Error("expected non-empty string for 90%")
	}
	if got := ColorPct(70.0); got == "" {
		t.Error("expected non-empty string for 70%")
	}
	if got := ColorPct(30.0); got == "" {
		t.Error("expected non-empty string for 30%")
	}
}

func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && bytes.Contains([]byte(s), []byte(substr))
}
