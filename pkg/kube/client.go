package kube

import (
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/metrics/pkg/client/clientset/versioned"
)

// Client wraps the Kubernetes API client and metrics client.
type Client struct {
	Clientset     kubernetes.Interface
	MetricsClient versioned.Interface
}

// NewClient creates a Kubernetes client from the given kubeconfig path.
func NewClient(kubeconfig string) (*Client, error) {
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to build kubeconfig: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes client: %w", err)
	}

	metricsClient, err := versioned.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create metrics client: %w", err)
	}

	return &Client{
		Clientset:     clientset,
		MetricsClient: metricsClient,
	}, nil
}

// NewClientFromInterfaces creates a Client from pre-built interfaces (useful for testing).
func NewClientFromInterfaces(clientset kubernetes.Interface, metricsClient versioned.Interface) *Client {
	return &Client{
		Clientset:     clientset,
		MetricsClient: metricsClient,
	}
}
