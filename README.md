# operation-configmap

A Crossplane operation function that automatically creates and configures ConfigMaps when new Namespaces are created, based on a defined naming convention.

## Overview

This project implements a Crossplane WatchOperation that monitors Namespace resources on your Upbound Crossplane controlplane. When a new namespace matching a specific naming pattern is created, the operation automatically generates a ConfigMap with environment-specific configuration data extracted from the namespace name.

### Use Case

This operation is designed for multi-environment, multi-region application deployments where:
- Namespaces follow a consistent naming convention: `{ENVIRONMENT}-{REGION}-{APPLICATION}`
- Each namespace requires environment-specific configuration
- Configuration should be automatically provisioned without manual intervention

**Example**: Creating a namespace `prod-uswest2-myapp` automatically generates a ConfigMap in that namespace with:
- `environment: prod`
- `region: uswest2`
- `application: myapp`
- Additional default configuration values present in `default-config` ConfigMap in the `default` namespace

## How It Works

1. **Watch**: The operation watches for Namespace events
2. **Validate**: Checks if the namespace name matches the naming convention regex
3. **Extract**: Parses environment, region, and application from the namespace name
4. **Generate**: Creates a ConfigMap with extracted values plus default configuration
5. **Mark Complete**: Annotates the namespace to prevent duplicate processing

### Namespace Naming Convention

The function expects namespaces to follow this pattern:

```
{ENVIRONMENT}-{REGION}-{APPLICATION}
```

- **ENVIRONMENT**: `dev`, `test`, or `prod`
- **REGION**: Lowercase letters optionally followed by a digit (e.g., `uswest2`, `useast1`, `eucentral1`)up 
- **APPLICATION**: Lowercase alphanumeric with hyphens (e.g., `myapp`, `api-service`)

**Valid Examples**:
- `dev-uswest2-backend`
- `prod-eucentral1-frontend-api`
- `test-useast1-worker`

**Invalid Examples**:
- `production-us-west-2-myapp` (environment not in allowed list)
- `dev_uswest2_myapp` (underscores not allowed)
- `dev-myapp` (missing region)

## Architecture

```
┌─────────────────┐
│   Namespace     │
│   (created)     │
└────────┬────────┘
         │
         │ triggers
         ▼
┌─────────────────────────┐
│  WatchOperation         │
│  configmap-creation     │
└────────┬────────────────┘
         │
         │ executes
         ▼
┌─────────────────────────┐
│  Composition Function   │
│  cf-creation            │
│                         │
│  1. Get namespace       │
│  2. Validate name       │
│  3. Parse components    │
│  4. Update ConfigMap    │
│  5. Mark complete       │
└────────┬────────────────┘
         │
         │ creates
         ▼
┌─────────────────────────┐
│  ConfigMap              │
│  (in namespace)         │
└─────────────────────────┘
```

## Prerequisites

- [Crossplane](https://crossplane.io/) installed on your Kubernetes cluster
- [Upbound CLI](https://docs.upbound.io/cli/) for building and deploying
- Go 1.24.9 (for local development)
- kubectl access to your cluster

## Installation

### 1. Build and Push the Function

```bash
# Build the function
up project build

# Push to your registry (update repository in upbound.yaml first)
up project push
```

### 2. Deploy to Your Cluster

```bash
# Deploy the project (includes function and operation)
# This also port forwards the Upbound Crossplane console to 8080 accessible via http://http://127-0-0-1.nip.io:8080
up project run --local --ingress --ingress-port 8080:80
```

### 3. Create the Default ConfigMap

The operation requires a default ConfigMap to use as a template:

```bash
kubectl apply -f examples/configmap.yaml
```

This creates a ConfigMap named `default-config` in the `default` namespace with default values:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: default-config
  namespace: default
data:
  ingress: "127.0.0.1.nip.io"
  vpcId: vpc-12345678
  image: nginx
```

### 4. Verify Installation

Check that the operation is running:

```bash
kubectl get watchoperation
```

You should see:

```
NAME                 AGE
configmap-creation   1m
```

## Configuration

### Customizing the Naming Convention

Edit the regex pattern in `functions/cf-creation/fn.go:143`:

```go
// Current pattern: {env}-{region}-{app}
pattern := `^(dev|test|prod)-([a-z]+(?:[0-9])?)-([a-z0-9]+(?:-[a-z0-9]+)*)$`
```

### Customizing ConfigMap Data

Modify the `updateConfigMap` function in `functions/cf-creation/fn.go:128-190` to add or change the data fields generated in the ConfigMap.

Example - adding a new field:

```go
data["cluster"] = "eks-cluster-01"
data["team"] = "platform"
```

### Changing the Default ConfigMap

Update the `requiredResources` section in `operations/configmap-creation/operation.yaml:14-19` to reference a different ConfigMap:

```yaml
requiredResources:
  - requirementName: configmap
    apiVersion: v1
    kind: ConfigMap
    name: my-custom-template   # Change this
    namespace: default         # And this
```

## Usage

### Creating a Namespace

Simply create a namespace that matches the naming convention:

```bash
kubectl create namespace prod-uswest2-myapp
```

### Verifying ConfigMap Creation

Check that the ConfigMap was created:

```bash
kubectl get configmap -n prod-uswest2-myapp
```

View the ConfigMap contents:

```bash
kubectl describe configmap default-config -n prod-uswest2-myapp
```

Expected output:

```yaml
Data
====
region:
----
uswest2
vpcId:
----
vpc-12345678
application:
----
myapp
environment:
----
prod
image:
----
nginx
ingress:
----
127.0.0.1.nip.io
```

### Checking Operation Status

Check if the namespace has been processed:

```bash
kubectl get namespace prod-uswest2-myapp -o yaml | grep operation.fn.crossplane.io/complete
```

You should see the annotation:

```yaml
operation.fn.crossplane.io/complete: "True"
```

## Cleanup

### Shutdown local environment
To shutdown the local kind cluster and cleanup resources run:
```bash
up project stop
```

from the root of the project directory.

## Development

### Project Structure

```
.
├── functions/
│   └── cf-creation/          # Composition function code
│       ├── fn.go             # Main function logic
│       └── main.go           # Entry point
├── operations/
│   └── configmap-creation/   # Operation definition
│       └── operation.yaml    # WatchOperation spec
├── examples/
│   ├── configmap.yaml        # Default ConfigMap template
│   └── namespace.yaml        # Example namespace
├── tests/
│   └── operationtest-cf-creation/  # Operation tests
└── upbound.yaml              # Project metadata
```

### Adding New Features

To extend the function's capabilities:

1. Modify the `RunFunction` method in `fn.go`
2. Update the `updateConfigMap` function for different data transformations
3. Rebuild and redeploy

## Limitations

- Only processes namespaces matching the specific naming pattern
- Requires a default ConfigMap to exist before operations can run
- Each namespace is processed only once (marked with completion annotation)
- Does not handle namespace updates or deletions

## License

Apache-2.0 - See [LICENSE](LICENSE) file for details

## Acknowledgments

Built with:
- [Crossplane](https://crossplane.io/) - Cloud Native Control Planes
- [Crossplane Function SDK](https://github.com/crossplane/function-sdk-go) - Go SDK for composition functions
- [Upbound](https://upbound.io/) - Control Plane platform
