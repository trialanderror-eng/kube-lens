package health

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/fatih/color"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	"github.com/olujuwondare/kube-lens/pkg/output"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Run executes all health checks and writes output to w.
func Run(ctx context.Context, client *kube.Client, w io.Writer) error {
	if err := NodeHealth(ctx, client, w); err != nil {
		return err
	}
	if err := PodSummary(ctx, client, w); err != nil {
		return err
	}
	if err := ResourceUtilization(ctx, client, w); err != nil {
		return err
	}
	return nil
}

// NodeHealth prints the status of all cluster nodes.
func NodeHealth(ctx context.Context, client *kube.Client, w io.Writer) error {
	output.PrintHeader(w, "Node Health")

	nodes, err := client.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing nodes: %w", err)
	}

	table := output.NewTable(w, "NODE", "STATUS", "ROLES", "VERSION", "AGE")

	for _, node := range nodes.Items {
		status := NodeStatus(node)
		roles := NodeRoles(node)

		age := time.Since(node.CreationTimestamp.Time).Round(time.Hour)
		ageStr := fmt.Sprintf("%dd", int(age.Hours()/24))

		coloredStatus := output.StatusColor(status).Sprint(status)
		table.AddRow(node.Name, coloredStatus, roles, node.Status.NodeInfo.KubeletVersion, ageStr)
	}

	table.Render()
	return nil
}

// NodeStatus returns "Ready" or "NotReady" for a node.
func NodeStatus(node corev1.Node) string {
	for _, cond := range node.Status.Conditions {
		if cond.Type == corev1.NodeReady {
			if cond.Status == corev1.ConditionTrue {
				return "Ready"
			}
			break
		}
	}
	return "NotReady"
}

// NodeRoles extracts the role labels from a node.
func NodeRoles(node corev1.Node) string {
	roles := ""
	for label := range node.Labels {
		if label == "node-role.kubernetes.io/control-plane" || label == "node-role.kubernetes.io/master" {
			if roles != "" {
				roles += ","
			}
			roles += "control-plane"
		} else if label == "node-role.kubernetes.io/worker" {
			if roles != "" {
				roles += ","
			}
			roles += "worker"
		}
	}
	if roles == "" {
		roles = "<none>"
	}
	return roles
}

// PodSummary prints a summary of pod phases across the cluster.
func PodSummary(ctx context.Context, client *kube.Client, w io.Writer) error {
	output.PrintHeader(w, "Pod Status Summary")

	pods, err := client.Clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	counts := CountPodPhases(pods.Items)

	green := color.New(color.FgGreen)
	yellow := color.New(color.FgYellow)
	red := color.New(color.FgRed)

	total := len(pods.Items)
	fmt.Fprintf(w, "  Total Pods: %d\n", total)
	green.Fprintf(w, "  Running:    %d\n", counts["Running"])
	yellow.Fprintf(w, "  Pending:    %d\n", counts["Pending"])
	fmt.Fprintf(w, "  Succeeded:  %d\n", counts["Succeeded"])
	red.Fprintf(w, "  Failed:     %d\n", counts["Failed"])
	fmt.Fprintf(w, "  Unknown:    %d\n", counts["Unknown"])

	return nil
}

// CountPodPhases counts pods by their phase.
func CountPodPhases(pods []corev1.Pod) map[string]int {
	counts := map[string]int{
		"Running":   0,
		"Pending":   0,
		"Succeeded": 0,
		"Failed":    0,
		"Unknown":   0,
	}
	for _, pod := range pods {
		phase := string(pod.Status.Phase)
		counts[phase]++
	}
	return counts
}

// ResourceUtilization prints CPU and memory usage per node.
func ResourceUtilization(ctx context.Context, client *kube.Client, w io.Writer) error {
	output.PrintHeader(w, "Resource Utilization")

	nodes, err := client.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing nodes: %w", err)
	}

	nodeMetrics, err := client.MetricsClient.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
	if err != nil {
		fmt.Fprintf(w, "  Warning: metrics-server not available, showing allocatable only\n\n")

		table := output.NewTable(w, "NODE", "CPU ALLOCATABLE", "MEMORY ALLOCATABLE")
		for _, node := range nodes.Items {
			cpuAlloc := node.Status.Allocatable.Cpu().String()
			memAlloc := fmt.Sprintf("%dMi", node.Status.Allocatable.Memory().Value()/(1024*1024))
			table.AddRow(node.Name, cpuAlloc, memAlloc)
		}
		table.Render()
		return nil
	}

	allocatable := make(map[string]corev1.ResourceList)
	for _, node := range nodes.Items {
		allocatable[node.Name] = node.Status.Allocatable
	}

	table := output.NewTable(w, "NODE", "CPU USAGE", "CPU %", "MEM USAGE", "MEM %")

	for _, nm := range nodeMetrics.Items {
		alloc, ok := allocatable[nm.Name]
		if !ok {
			continue
		}

		cpuUsage := nm.Usage.Cpu().MilliValue()
		cpuAlloc := alloc.Cpu().MilliValue()
		cpuPct := float64(0)
		if cpuAlloc > 0 {
			cpuPct = float64(cpuUsage) / float64(cpuAlloc) * 100
		}

		memUsage := nm.Usage.Memory().Value() / (1024 * 1024)
		memAlloc := alloc.Memory().Value() / (1024 * 1024)
		memPct := float64(0)
		if memAlloc > 0 {
			memPct = float64(memUsage) / float64(memAlloc) * 100
		}

		cpuPctStr := ColorPct(cpuPct)
		memPctStr := ColorPct(memPct)

		table.AddRow(
			nm.Name,
			fmt.Sprintf("%dm", cpuUsage),
			cpuPctStr,
			fmt.Sprintf("%dMi", memUsage),
			memPctStr,
		)
	}

	table.Render()
	return nil
}

// ColorPct returns a color-coded percentage string.
func ColorPct(pct float64) string {
	str := fmt.Sprintf("%.1f%%", pct)
	if pct > 85 {
		return color.New(color.FgRed).Sprint(str)
	} else if pct > 60 {
		return color.New(color.FgYellow).Sprint(str)
	}
	return color.New(color.FgGreen).Sprint(str)
}
