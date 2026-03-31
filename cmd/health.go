package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/olujuwondare/kube-lens/pkg/health"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	"github.com/spf13/cobra"
)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Display cluster health overview",
	Long: `Provides a comprehensive health overview of the Kubernetes cluster including
node status, pod status summary, and resource utilization percentages.`,
	RunE: runHealth,
}

func init() {
	rootCmd.AddCommand(healthCmd)
}

func runHealth(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	return health.Run(ctx, client, os.Stdout)
}
