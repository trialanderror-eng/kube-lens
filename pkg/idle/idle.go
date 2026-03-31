package idle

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

// SystemNamespaces are excluded from empty namespace detection.
var SystemNamespaces = map[string]bool{
	"kube-system": true, "kube-public": true,
	"kube-node-lease": true, "default": true,
}

// Run executes all idle resource checks and writes output to w.
func Run(ctx context.Context, client *kube.Client, namespace string, w io.Writer) error {
	if err := FindEmptyNamespaces(ctx, client, w); err != nil {
		return err
	}
	if err := FindOverprovisionedPods(ctx, client, namespace, w); err != nil {
		return err
	}
	if err := FindOrphanedConfigMaps(ctx, client, namespace, w); err != nil {
		return err
	}
	if err := FindOrphanedSecrets(ctx, client, namespace, w); err != nil {
		return err
	}
	return nil
}

// FindEmptyNamespaces finds non-system namespaces with no pods.
func FindEmptyNamespaces(ctx context.Context, client *kube.Client, w io.Writer) error {
	output.PrintHeader(w, "Empty Namespaces")

	namespaces, err := client.Clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing namespaces: %w", err)
	}

	var empty []string
	for _, ns := range namespaces.Items {
		if SystemNamespaces[ns.Name] {
			continue
		}
		pods, err := client.Clientset.CoreV1().Pods(ns.Name).List(ctx, metav1.ListOptions{Limit: 1})
		if err != nil {
			continue
		}
		if len(pods.Items) == 0 {
			empty = append(empty, ns.Name)
		}
	}

	if len(empty) == 0 {
		color.New(color.FgGreen).Fprintln(w, "  No empty namespaces found.")
	} else {
		color.New(color.FgYellow).Fprintf(w, "  Found %d empty namespace(s):\n", len(empty))
		for _, ns := range empty {
			fmt.Fprintf(w, "    - %s\n", ns)
		}
	}

	return nil
}

// FindOverprovisionedPods finds pods where resource requests are < 10% of limits.
func FindOverprovisionedPods(ctx context.Context, client *kube.Client, namespace string, w io.Writer) error {
	output.PrintHeader(w, "Overprovisioned Pods (Requests < 10%% of Limits)")

	pods, err := client.Clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	table := output.NewTable(w, "NAMESPACE", "POD", "CONTAINER", "RESOURCE", "REQUEST", "LIMIT", "RATIO")
	found := 0

	for _, pod := range pods.Items {
		if pod.Status.Phase != "Running" {
			continue
		}
		for _, c := range pod.Spec.Containers {
			cpuReq := c.Resources.Requests.Cpu().MilliValue()
			cpuLim := c.Resources.Limits.Cpu().MilliValue()
			if cpuLim > 0 && cpuReq > 0 {
				ratio := float64(cpuReq) / float64(cpuLim) * 100
				if ratio < 10 {
					table.AddRow(
						pod.Namespace, pod.Name, c.Name, "cpu",
						fmt.Sprintf("%dm", cpuReq),
						fmt.Sprintf("%dm", cpuLim),
						color.New(color.FgRed).Sprintf("%.1f%%", ratio),
					)
					found++
				}
			}

			memReq := c.Resources.Requests.Memory().Value()
			memLim := c.Resources.Limits.Memory().Value()
			if memLim > 0 && memReq > 0 {
				ratio := float64(memReq) / float64(memLim) * 100
				if ratio < 10 {
					table.AddRow(
						pod.Namespace, pod.Name, c.Name, "memory",
						fmt.Sprintf("%dMi", memReq/(1024*1024)),
						fmt.Sprintf("%dMi", memLim/(1024*1024)),
						color.New(color.FgRed).Sprintf("%.1f%%", ratio),
					)
					found++
				}
			}
		}
	}

	if found == 0 {
		color.New(color.FgGreen).Fprintln(w, "  No overprovisioned pods found.")
	} else {
		table.Render()
	}

	return nil
}

// ReferencedConfigMaps builds a set of ConfigMap keys referenced by pods.
func ReferencedConfigMaps(pods []corev1.Pod) map[string]bool {
	referenced := make(map[string]bool)
	for _, pod := range pods {
		for _, vol := range pod.Spec.Volumes {
			if vol.ConfigMap != nil {
				key := pod.Namespace + "/" + vol.ConfigMap.Name
				referenced[key] = true
			}
		}
		for _, c := range pod.Spec.Containers {
			for _, envFrom := range c.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					key := pod.Namespace + "/" + envFrom.ConfigMapRef.Name
					referenced[key] = true
				}
			}
		}
	}
	return referenced
}

// FindOrphanedConfigMaps finds ConfigMaps not referenced by any pod.
func FindOrphanedConfigMaps(ctx context.Context, client *kube.Client, namespace string, w io.Writer) error {
	output.PrintHeader(w, "Orphaned ConfigMaps")

	configMaps, err := client.Clientset.CoreV1().ConfigMaps(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing configmaps: %w", err)
	}

	pods, err := client.Clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	referenced := ReferencedConfigMaps(pods.Items)

	systemPrefixes := []string{"kube-root-ca.crt"}
	table := output.NewTable(w, "NAMESPACE", "CONFIGMAP", "AGE")
	found := 0

	for _, cm := range configMaps.Items {
		skip := false
		for _, prefix := range systemPrefixes {
			if cm.Name == prefix {
				skip = true
				break
			}
		}
		if skip {
			continue
		}

		key := cm.Namespace + "/" + cm.Name
		if !referenced[key] {
			age := time.Since(cm.CreationTimestamp.Time).Round(time.Hour)
			table.AddRow(cm.Namespace, cm.Name, fmt.Sprintf("%dd", int(age.Hours()/24)))
			found++
		}
	}

	if found == 0 {
		color.New(color.FgGreen).Fprintln(w, "  No orphaned ConfigMaps found.")
	} else {
		color.New(color.FgYellow).Fprintf(w, "  Found %d orphaned ConfigMap(s):\n\n", found)
		table.Render()
	}

	return nil
}

// ReferencedSecrets builds a set of Secret keys referenced by pods.
func ReferencedSecrets(pods []corev1.Pod) map[string]bool {
	referenced := make(map[string]bool)
	for _, pod := range pods {
		for _, vol := range pod.Spec.Volumes {
			if vol.Secret != nil {
				key := pod.Namespace + "/" + vol.Secret.SecretName
				referenced[key] = true
			}
		}
		for _, c := range pod.Spec.Containers {
			for _, envFrom := range c.EnvFrom {
				if envFrom.SecretRef != nil {
					key := pod.Namespace + "/" + envFrom.SecretRef.Name
					referenced[key] = true
				}
			}
		}
		for _, ips := range pod.Spec.ImagePullSecrets {
			key := pod.Namespace + "/" + ips.Name
			referenced[key] = true
		}
	}
	return referenced
}

// FindOrphanedSecrets finds Secrets not referenced by any pod.
func FindOrphanedSecrets(ctx context.Context, client *kube.Client, namespace string, w io.Writer) error {
	output.PrintHeader(w, "Orphaned Secrets")

	secrets, err := client.Clientset.CoreV1().Secrets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing secrets: %w", err)
	}

	pods, err := client.Clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("listing pods: %w", err)
	}

	referenced := ReferencedSecrets(pods.Items)

	// Also mark service account token secrets
	serviceAccounts, err := client.Clientset.CoreV1().ServiceAccounts(namespace).List(ctx, metav1.ListOptions{})
	if err == nil {
		for _, sa := range serviceAccounts.Items {
			for _, s := range sa.Secrets {
				key := sa.Namespace + "/" + s.Name
				referenced[key] = true
			}
		}
	}

	table := output.NewTable(w, "NAMESPACE", "SECRET", "TYPE", "AGE")
	found := 0

	for _, secret := range secrets.Items {
		if secret.Type == "kubernetes.io/service-account-token" {
			continue
		}
		if secret.Type == "helm.sh/release.v1" {
			continue
		}

		key := secret.Namespace + "/" + secret.Name
		if !referenced[key] {
			age := time.Since(secret.CreationTimestamp.Time).Round(time.Hour)
			table.AddRow(
				secret.Namespace, secret.Name,
				string(secret.Type),
				fmt.Sprintf("%dd", int(age.Hours()/24)),
			)
			found++
		}
	}

	if found == 0 {
		color.New(color.FgGreen).Fprintln(w, "  No orphaned Secrets found.")
	} else {
		color.New(color.FgYellow).Fprintf(w, "  Found %d orphaned Secret(s):\n\n", found)
		table.Render()
	}

	return nil
}
