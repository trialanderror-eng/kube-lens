package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var kubeconfig string

var rootCmd = &cobra.Command{
	Use:   "kube-lens",
	Short: "A Kubernetes cluster inspection and diagnostics CLI tool",
	Long: `kube-lens provides rapid cluster diagnostics including health checks,
configuration drift detection, and idle resource identification.

Built for platform engineers who need quick visibility into cluster state.`,
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	defaultKubeconfig := os.Getenv("KUBECONFIG")
	if defaultKubeconfig == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			defaultKubeconfig = fmt.Sprintf("%s/.kube/config", home)
		}
	}
	rootCmd.PersistentFlags().StringVar(&kubeconfig, "kubeconfig", defaultKubeconfig, "path to kubeconfig file")
}
