package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/olujuwondare/kube-lens/pkg/drift"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	"github.com/spf13/cobra"
)

var driftNamespace string

var driftCmd = &cobra.Command{
	Use:   "drift",
	Short: "Detect configuration drift between running pods and their parent specs",
	Long: `Compares running pod specifications against their parent Deployment or StatefulSet
specs to detect image mismatches, environment variable differences, and resource spec drift.`,
	RunE: runDrift,
}

func init() {
	driftCmd.Flags().StringVarP(&driftNamespace, "namespace", "n", "", "namespace to inspect (default: all namespaces)")
	rootCmd.AddCommand(driftCmd)
}

func runDrift(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	return drift.Run(ctx, client, driftNamespace, os.Stdout)
}
