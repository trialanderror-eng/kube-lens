package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/olujuwondare/kube-lens/pkg/idle"
	"github.com/olujuwondare/kube-lens/pkg/kube"
	"github.com/spf13/cobra"
)

var idleNamespace string

var idleCmd = &cobra.Command{
	Use:   "idle",
	Short: "Find idle and underutilized resources",
	Long: `Identifies underutilized cluster resources including pods with low resource usage,
empty namespaces, and orphaned ConfigMaps and Secrets not mounted by any pod.`,
	RunE: runIdle,
}

func init() {
	idleCmd.Flags().StringVarP(&idleNamespace, "namespace", "n", "", "namespace to inspect (default: all namespaces)")
	rootCmd.AddCommand(idleCmd)
}

func runIdle(cmd *cobra.Command, args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := kube.NewClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("connecting to cluster: %w", err)
	}

	return idle.Run(ctx, client, idleNamespace, os.Stdout)
}
