# kube-lens

[![CI](https://github.com/olujuwondare/kube-lens/actions/workflows/ci.yml/badge.svg)](https://github.com/olujuwondare/kube-lens/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/olujuwondare/kube-lens)](https://goreportcard.com/report/github.com/olujuwondare/kube-lens)

A Kubernetes cluster inspection and diagnostics CLI tool built in Go. Provides rapid visibility into cluster health, configuration drift, and idle resources.

## Features

### `kube-lens health`
Cluster health overview including node status, pod status summary, and resource utilization percentages with color-coded output.

```bash
$ kube-lens health

=== Node Health ===
+------------------+--------+---------------+---------+-----+
| NODE             | STATUS | ROLES         | VERSION | AGE |
+------------------+--------+---------------+---------+-----+
| ip-10-0-1-100    | Ready  | control-plane | v1.29.2 | 45d |
| ip-10-0-2-200    | Ready  | worker        | v1.29.2 | 45d |
+------------------+--------+---------------+---------+-----+

=== Pod Status Summary ===
  Total Pods: 142
  Running:    138
  Pending:    2
  Succeeded:  2
  Failed:     0

=== Resource Utilization ===
+------------------+-----------+-------+-----------+-------+
| NODE             | CPU USAGE | CPU % | MEM USAGE | MEM % |
+------------------+-----------+-------+-----------+-------+
| ip-10-0-1-100    | 1250m     | 31.2% | 4096Mi    | 52.1% |
| ip-10-0-2-200    | 3800m     | 95.0% | 12288Mi   | 78.4% |
+------------------+-----------+-------+-----------+-------+
```

### `kube-lens drift`
Detects configuration drift between running pods and their parent Deployment/StatefulSet specs — catches image mismatches and environment variable differences.

```bash
$ kube-lens drift -n production

=== Configuration Drift Detection ===
  Found 1 drift(s):

+-----------+------------------+---------------------+-----------+-------+----------+----------+
| NAMESPACE | POD              | OWNER               | CONTAINER | FIELD | EXPECTED | ACTUAL   |
+-----------+------------------+---------------------+-----------+-------+----------+----------+
| prod      | api-server-abc12 | Deployment/api-srv  | api       | image | v2.1.0   | v2.0.9   |
+-----------+------------------+---------------------+-----------+-------+----------+----------+
```

### `kube-lens idle`
Finds underutilized resources including overprovisioned pods, empty namespaces, and orphaned ConfigMaps/Secrets not referenced by any pod.

```bash
$ kube-lens idle -n staging

=== Empty Namespaces ===
  Found 2 empty namespace(s):
    - staging-old
    - test-deprecated

=== Overprovisioned Pods (Requests < 10% of Limits) ===
+-----------+------------------+-----------+----------+---------+-------+-------+
| NAMESPACE | POD              | CONTAINER | RESOURCE | REQUEST | LIMIT | RATIO |
+-----------+------------------+-----------+----------+---------+-------+-------+
| staging   | worker-5f8d9     | worker    | cpu      | 10m     | 2000m | 0.5%  |
+-----------+------------------+-----------+----------+---------+-------+-------+

=== Orphaned ConfigMaps ===
  Found 3 orphaned ConfigMap(s):

+-----------+------------------+-----+
| NAMESPACE | CONFIGMAP        | AGE |
+-----------+------------------+-----+
| staging   | old-app-config   | 90d |
+-----------+------------------+-----+
```

## Installation

```bash
go install github.com/olujuwondare/kube-lens@latest
```

Or build from source:

```bash
git clone https://github.com/olujuwondare/kube-lens.git
cd kube-lens
go build -o kube-lens .
```

## Usage

```bash
# Cluster health overview
kube-lens health

# Detect config drift (all namespaces)
kube-lens drift

# Detect drift in a specific namespace
kube-lens drift -n production

# Find idle resources
kube-lens idle

# Use a custom kubeconfig
kube-lens health --kubeconfig /path/to/kubeconfig
```

## Requirements

- Go 1.22+
- Access to a Kubernetes cluster
- metrics-server (optional, for resource utilization in `health`)

## Development

```bash
# Build
make build

# Run tests
make test

# Run tests with coverage
make test-coverage

# Lint
make lint

# Build snapshot release (multi-platform)
make snapshot
```

### Project Structure

```
cmd/           CLI command definitions (cobra)
pkg/
  kube/        Kubernetes client wrapper
  output/      Table rendering and formatting
  health/      Cluster health checks
  drift/       Configuration drift detection
  idle/        Idle resource detection
```

## License

MIT
