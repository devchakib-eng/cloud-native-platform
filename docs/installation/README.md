# Cloud Native Platform — Installation and Operations Guide

## 1. Overview

This guide describes how to prepare a Kubernetes cluster and deploy the Cloud Native Platform from this repository.

The project contains:

- A Go HTTP API backed by PostgreSQL 16.
- Kubernetes manifests for the API, PostgreSQL, namespaces, networking and application configuration.
- Argo CD Applications that deploy the platform and its supporting components.
- Envoy Gateway and the Kubernetes Gateway API for in-cluster HTTP routing.
- An ngrok agent that exposes the Gateway through an outbound tunnel.
- Metrics Server and a Prometheus/Grafana/Alertmanager monitoring stack.
- GitHub Actions CI/CD, with container images published to GitHub Container Registry (GHCR).

Repository: https://github.com/devchakib-eng/cloud-native-platform

The guide documents the configuration currently present in the repository. It distinguishes components managed by this repository from cluster-level prerequisites that must already be installed.

## 2. Repository layout

The main directories are:

```text
.
├── .github/workflows/ci.yaml
├── application/backend-go/
│   ├── Dockerfile
│   ├── main.go
│   ├── database.go
│   ├── migrations/
│   ├── main_test.go
│   └── main_integration_test.go
├── docs/
│   ├── architecture/
│   ├── disaster-recovery/
│   └── installation/README.md
├── gitops/
│   ├── application.yaml
│   ├── envoy-gateway/
│   ├── envoy-gateway-crds/
│   ├── metrics-server/
│   └── monitoring/
└── kubernetes/
    ├── application/
    ├── database/
    ├── infrastructure/
    ├── namespaces/
    ├── networking/
    └── security/
```

The two configuration directories have different roles:

- `kubernetes/` contains Kubernetes resources and Argo CD child Application objects. The root Argo CD Application recursively watches this directory.
- `gitops/` contains the Helm wrapper charts, values files and templates referenced by the child Applications. It is not directly included by the root directory Application.

## 3. Architecture at a glance

### 3.1 Application and database

The application runs in namespace `cloud-platform`.

| Resource | Purpose |
|---|---|
| Deployment `cloud-native-platform` | Runs four backend replicas. |
| Service `cloud-native-platform-service` | ClusterIP service on port 80, forwarding to container port 8080. |
| StatefulSet `postgres` | Runs one PostgreSQL instance. |
| Service `postgres-service` | Provides the backend with a stable PostgreSQL endpoint on port 5432. |
| Headless Service `postgres-headless` | Provides the stable network identity required by the PostgreSQL StatefulSet. |
| PVC `postgres-data-postgres-0` | Persists the PostgreSQL data directory. |

The backend connects to `postgres-service:5432`. PostgreSQL credentials are read from the Kubernetes Secret `postgres-credentials`.

### 3.2 Request path

The configured external request path is:

1. A client connects to the ngrok endpoint.
2. The ngrok agent forwards the request to the Envoy Gateway service inside the cluster.
3. The `cloud-platform-gateway` Gateway accepts HTTP traffic on port 80.
4. The `cloud-platform-route` HTTPRoute forwards requests to `cloud-native-platform-service:80`.
5. The Service selects backend Pods listening on port 8080.

The Envoy proxy Service is configured as `ClusterIP`; external exposure is provided by the ngrok agent, not by a LoadBalancer Service.

### 3.3 Supporting components

| Component | Configuration location | Role |
|---|---|---|
| Envoy Gateway | `kubernetes/infrastructure/`, `kubernetes/networking/`, `gitops/envoy-gateway*/` | Gateway API controller and Envoy proxy. |
| Metrics Server | `kubernetes/infrastructure/metrics-server.yaml`, `gitops/metrics-server/` | Provides resource metrics to Kubernetes. |
| Monitoring | `kubernetes/infrastructure/monitoring.yaml`, `gitops/monitoring/` | Prometheus, Grafana, Alertmanager and alert rules. |
| ngrok agent | `kubernetes/infrastructure/ngrok-agent.yaml`, `kubernetes/networking/ngrok-agent-config.yaml` | Outbound tunnel to the Envoy Gateway service. |
| Sealed Secrets | Referenced by SealedSecret resources | Decrypts sealed credentials inside the cluster. |
| Longhorn | Referenced by monitoring PVCs | Persistent storage for monitoring components. |

## 4. Prerequisites

The following items must be available before deploying the repository to a new cluster.

### 4.1 Kubernetes cluster and tools

- A working Kubernetes cluster and a `kubectl` context with administrative permissions.
- Working cluster DNS and pod networking.
- Network access from the nodes to the required container registries and chart repositories.
- `kubectl`, Git and Helm installed on the administration workstation.
- An Argo CD installation in namespace `argocd`.

Check cluster access:

```bash
kubectl cluster-info
kubectl get nodes -o wide
```

### 4.2 Storage drivers

The repository references two StorageClasses, but does not install either storage platform:

- `csi-hostpath-wffc` for PostgreSQL.
- `longhorn` for Prometheus, Grafana and Alertmanager.

Install and verify the relevant CSI drivers and StorageClasses before creating the applications that use them.

**PostgreSQL storage:** the StatefulSet explicitly requests `csi-hostpath-wffc`. This is intentionally retained; this guide does not migrate PostgreSQL to Longhorn.

The current StorageClass configuration is:

```yaml
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: csi-hostpath-wffc
provisioner: hostpath.csi.k8s.io
reclaimPolicy: Delete
volumeBindingMode: WaitForFirstConsumer
```

The CSI Hostpath driver itself must be installed separately. Creating this StorageClass alone does not install the driver.

Verify the class:

```bash
kubectl get storageclass csi-hostpath-wffc -o yaml
```

The `Delete` reclaim policy is important: deleting the PVC can cause the dynamically provisioned volume to be deleted. CSI Hostpath is suitable for this lab configuration, but it does not provide replicated, highly available database storage.

**Monitoring storage:** install Longhorn separately and make sure the StorageClass `longhorn` is available before the monitoring Application provisions its PVCs.

```bash
kubectl get storageclass longhorn
```

### 4.3 Cluster-level controllers and CRDs

Install these prerequisites before applying the root Application:

- **Argo CD** in namespace `argocd`.
- **Sealed Secrets controller**, including its CRDs. The repository contains SealedSecret resources but does not install the controller.
- **CSI Hostpath driver** and the `csi-hostpath-wffc` StorageClass.
- **Longhorn** and its `longhorn` StorageClass.
- **Kubernetes Gateway API CRDs.** The Envoy Gateway CRD chart values in this repository enable Envoy Gateway CRDs but set Gateway API CRD installation to disabled. The Gateway API CRDs must therefore already exist in the cluster.

Check the relevant CRDs before deployment:

```bash
kubectl get crd sealedsecrets.bitnami.com
kubectl get crd gateways.gateway.networking.k8s.io
kubectl get crd httproutes.gateway.networking.k8s.io
kubectl get crd gatewayclasses.gateway.networking.k8s.io
```

If a CRD is missing, install the corresponding controller/API CRDs using its official installation procedure before proceeding.

## 5. Prepare PostgreSQL credentials

The PostgreSQL StatefulSet and backend Deployment both reference a Secret named `postgres-credentials` in namespace `cloud-platform`.

The Secret must contain these keys:

- `POSTGRESQL_USER`
- `POSTGRESQL_PASSWORD`
- `POSTGRESQL_DATABASE`

Create the application namespace:

```bash
kubectl apply -f kubernetes/namespaces/cloud-platform.yaml
```

Read the database password without echoing it:

```bash
read -s -p "PostgreSQL password: " POSTGRESQL_PASSWORD
echo
```

Create the Secret:

```bash
kubectl create secret generic postgres-credentials \
  -n cloud-platform \
  --from-literal=POSTGRESQL_USER=appuser \
  --from-literal=POSTGRESQL_PASSWORD="$POSTGRESQL_PASSWORD" \
  --from-literal=POSTGRESQL_DATABASE=appdb
```

Remove the shell variable:

```bash
unset POSTGRESQL_PASSWORD
```

Check the Secret metadata and key names without printing its values:

```bash
kubectl describe secret postgres-credentials -n cloud-platform
```

If the Secret already exists, do not run the `kubectl create secret` command again. Verify that the existing Secret has the expected keys and values through your approved secret-management process.

Do not commit plaintext credentials to Git. Kubernetes Secret data is Base64-encoded; Base64 is not encryption.

## 6. Install Argo CD

The existing lab uses Argo CD v3.6.6. On a new cluster, install the version selected for that environment. To reproduce the lab version:

```bash
kubectl create namespace argocd
kubectl apply -n argocd \
  --server-side \
  --force-conflicts \
  -f https://raw.githubusercontent.com/argoproj/argo-cd/v3.6.6/manifests/install.yaml
```

Wait for the Deployments:

```bash
kubectl wait \
  --for=condition=Available \
  deployment \
  --all \
  -n argocd \
  --timeout=300s
```

Wait for the application controller StatefulSet:

```bash
kubectl rollout status \
  statefulset/argocd-application-controller \
  -n argocd \
  --timeout=300s
```

Check the Pods:

```bash
kubectl get pods -n argocd
```

## 7. Bootstrap the root Argo CD Application

The root Application manifest is `gitops/application.yaml`. Apply it from the repository root:

```bash
kubectl apply -f gitops/application.yaml
```

Its key settings are:

| Setting | Value |
|---|---|
| Application | `cloud-native-platform` |
| Namespace | `argocd` |
| Repository | `https://github.com/devchakib-eng/cloud-native-platform.git` |
| Target revision | `main` |
| Source path | `kubernetes` |
| Directory recursion | Enabled |
| Destination cluster | In-cluster Kubernetes API |
| Destination namespace | `cloud-platform` |
| Automated sync | Enabled |
| Pruning | Disabled (`Prune=false`) |
| Self-heal | Not explicitly enabled |

The destination namespace is the default namespace for resources without an explicit namespace. Resources in the repository that specify another namespace, including child Argo CD Applications in `argocd`, retain that explicit namespace.

The root Application recursively applies the Kubernetes directory. This includes child Argo CD Applications that load the Helm configurations from `gitops/`:

- `envoy-gateway-crds`
- `envoy-gateway`
- `metrics-server`
- `monitoring`

The child Applications have their own sync policies. For example, the metrics-server and monitoring Applications enable automated pruning and self-healing, while the Envoy Gateway CRD Application disables pruning. Do not assume that the root Application's `Prune=false` setting describes every child Application.

Check the root Application and child Applications:

```bash
kubectl get applications -n argocd
kubectl get applications -n argocd cloud-native-platform
```

If the Argo CD CLI is installed:

```bash
argocd app get cloud-native-platform
```

The root Application does not directly watch `gitops/`; it watches `kubernetes/`. The child Applications reference their respective paths under `gitops/`.

**CRD ordering:** Envoy Gateway and Gateway API custom resources depend on their CRDs. On a fresh cluster, allow the CRD Application to finish installing its CRDs before expecting the GatewayClass, Gateway and HTTPRoute resources to become healthy. If an initial sync reports missing custom resource kinds, inspect the child Application and CRD status, then retry synchronization after the CRDs are established.

## 8. PostgreSQL deployment and schema initialization

### 8.1 StatefulSet configuration

The PostgreSQL StatefulSet is defined in:

`kubernetes/database/postgres-statefulset.yaml`

It currently configures:

- One PostgreSQL Pod.
- Image `quay.io/sclorg/postgresql-16-c9s:latest`.
- Container port 5432.
- Credentials and database name from `postgres-credentials`.
- A 1 GiB ReadWriteOnce PVC using `csi-hostpath-wffc`.
- Data mounted at `/var/lib/pgsql/data`.

The StatefulSet creates the PVC through `volumeClaimTemplates`. The expected claim name for ordinal zero is `postgres-data-postgres-0`.

Wait for PostgreSQL:

```bash
kubectl rollout status statefulset/postgres \
  -n cloud-platform \
  --timeout=300s
```

Check the PVC:

```bash
kubectl get pvc -n cloud-platform
```

The PostgreSQL PVC should reach `Bound`.

### 8.2 Run the initial SQL migration

The schema migration is stored at:

`application/backend-go/migrations/001_create_visitors.sql`

It creates the `visitors` table with:

| Column | Type | Behavior |
|---|---|---|
| `id` | `BIGSERIAL` | Primary key. |
| `name` | `TEXT` | Required. |
| `created_at` | `TIMESTAMPTZ` | Required; defaults to `NOW()`. |

The backend does not automatically run migrations at startup. Run the initial migration against the target database after PostgreSQL is ready and before relying on visitor endpoints.

From the repository root:

```bash
kubectl exec -i -n cloud-platform postgres-0 -- \
  sh -c 'PGPASSWORD="$POSTGRESQL_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRESQL_USER" -d "$POSTGRESQL_DATABASE"' \
  < application/backend-go/migrations/001_create_visitors.sql
```

The SQL file currently uses `CREATE TABLE visitors` without `IF NOT EXISTS`. Run it only when initializing a database that does not already contain the table. Do not blindly rerun it against an existing database.

Verify the table:

```bash
kubectl exec -n cloud-platform postgres-0 -- \
  sh -c 'PGPASSWORD="$POSTGRESQL_PASSWORD" psql -U "$POSTGRESQL_USER" -d "$POSTGRESQL_DATABASE" -c "\\d visitors"'
```

The readiness endpoint checks database connectivity, not the existence of the `visitors` table. Consequently, the backend may become Ready even if the migration has not yet been run; visitor read/write requests will fail until the table exists.

## 9. Backend behavior and API

The Go backend is in `application/backend-go/`. It uses `pgx/v5` and a PostgreSQL connection pool.

At startup, it reads the following environment variables:

- `POSTGRESQL_HOST`
- `POSTGRESQL_PORT`
- `POSTGRESQL_USER`
- `POSTGRESQL_PASSWORD`
- `POSTGRESQL_DATABASE`

The Kubernetes Deployment supplies the host and port directly and reads the user, password and database name from `postgres-credentials`.

The backend attempts to establish a working database connection before starting its HTTP server. It retries the database ping every two seconds, with a 60-second startup context timeout. If initialization fails, the process exits rather than starting an HTTP server without a database connection.

The HTTP server listens on port 8080.

| Method | Path | Purpose |
|---|---|---|
| GET | `/` | Returns a short API identification string. |
| GET | `/api/v1/health` | Process/HTTP health endpoint; does not ping PostgreSQL. |
| GET | `/api/v1/ready` | Readiness endpoint; pings PostgreSQL with a two-second request timeout. |
| GET | `/api/v1/info` | Returns API name, version and status. |
| POST | `/api/v1/greet` | Returns a greeting for a non-empty name. |
| POST | `/api/v1/visitors` | Inserts a visitor and returns the created record. |
| GET | `/api/v1/visitors` | Returns visitors ordered by ID. |

The Deployment uses:

- `startupProbe` against `/api/v1/health`.
- `livenessProbe` against `/api/v1/health`.
- `readinessProbe` against `/api/v1/ready`.

This separates process health from database readiness: the process can be alive while temporarily not ready to receive application traffic.

## 10. Verify the application

Check the Deployment, Pods and Services:

```bash
kubectl get deployments -n cloud-platform
kubectl get pods -n cloud-platform -o wide
kubectl get services -n cloud-platform
```

The backend Deployment requests four replicas.

Wait for the rollout:

```bash
kubectl rollout status deployment/cloud-native-platform \
  -n cloud-platform \
  --timeout=300s
```

Check the image reference:

```bash
kubectl get deployment cloud-native-platform \
  -n cloud-platform \
  -o jsonpath='{.spec.template.spec.containers[0].image}{"\\n"}'
```

### 10.1 Test locally with port-forward

The backend Service is a ClusterIP Service. For a temporary local test:

```bash
kubectl port-forward \
  -n cloud-platform \
  svc/cloud-native-platform-service \
  8080:80
```

Keep the port-forward running and use another terminal:

```bash
curl http://localhost:8080/
curl http://localhost:8080/api/v1/health
curl http://localhost:8080/api/v1/ready
curl http://localhost:8080/api/v1/info
```

Create a visitor:

```bash
curl -X POST http://localhost:8080/api/v1/visitors \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice"}'
```

List visitors:

```bash
curl http://localhost:8080/api/v1/visitors
```

A successful visitor creation returns HTTP `201 Created`.

### 10.2 Test through the Gateway

The repository defines an HTTP Gateway and HTTPRoute in namespace `cloud-platform`. The ngrok agent configuration forwards to the Envoy Gateway service inside the cluster.

Check the networking resources:

```bash
kubectl get gatewayclass
kubectl get gateway -n cloud-platform
kubectl get httproute -n cloud-platform
kubectl get pods -n envoy-gateway-system -o wide
kubectl get pods -n ngrok-system -o wide
```

The Envoy proxy Deployment is configured with one replica and a node selector for `k8sworker1`. The ngrok agent also has one replica pinned to `k8sworker1`.

The ngrok agent uses the SealedSecret `ngrok-credentials` in namespace `ngrok-system`, which must be decrypted by the Sealed Secrets controller. The ngrok ConfigMap defines the endpoint named `cloud-platform` and forwards it to the configured Envoy Gateway Service DNS name. If the Gateway-generated Service name changes, review the upstream URL in `kubernetes/networking/ngrok-agent-config.yaml`.

## 11. Monitoring and metrics

### 11.1 Metrics Server

The Metrics Server child Application installs chart version 3.14.0 in namespace `kube-system`. Its values configure one replica, a node selector for `k8sworker1`, and CPU/memory requests.

Verify:

```bash
kubectl get deployment metrics-server -n kube-system
kubectl top nodes
kubectl top pods -A
```

### 11.2 Prometheus, Grafana and Alertmanager

The monitoring child Application installs `kube-prometheus-stack` chart version 96.2.1 in namespace `monitoring`.

Current repository values include:

| Component | Retention / storage | StorageClass |
|---|---|---|
| Prometheus | 7 days / 5 GiB | `longhorn` |
| Grafana | Persistent volume / 1 GiB | `longhorn` |
| Alertmanager | 72 hours / 1 GiB | `longhorn` |

The values file also defines resource requests and limits for Prometheus, Grafana, Alertmanager and the Prometheus Operator.

The repository includes:

- A `PrometheusRule` named `platform-node-alerts`, which raises `KubernetesNodeNotReady` when a node remains NotReady or Unknown for more than two minutes.
- An `AlertmanagerConfig` named `discord-notifications`, which routes alerts to the Discord receiver, groups by alert name and severity, excludes the `Watchdog` alert, and sends resolved notifications.
- A SealedSecret named `discord-webhook` in namespace `monitoring`.

The Sealed Secrets controller and Longhorn must be operational for the sealed webhook Secret and monitoring PVCs to become usable.

Check the monitoring resources:

```bash
kubectl get pods -n monitoring
kubectl get pvc -n monitoring
kubectl get prometheusrules -n monitoring
kubectl get alertmanagerconfigs -n monitoring
```

Do not print or commit decrypted webhook values.

## 12. CI/CD workflow

The workflow is defined in `.github/workflows/ci.yaml` and is named `Backend CI`.

### 12.1 Triggers

The workflow runs for:

- Pushes to `main`.
- Pull requests targeting `main`.

Both triggers are path-filtered to changes under `application/backend-go/**` or changes to `.github/workflows/ci.yaml`.

### 12.2 Backend tests job

The `backend-tests` job runs on `ubuntu-latest` and starts a temporary PostgreSQL 16 service for integration testing.

It performs these steps:

1. Checks out the repository.
2. Sets up Go 1.26.5.
3. Applies `migrations/001_create_visitors.sql` to the temporary PostgreSQL service.
4. Runs unit tests with `go test -v ./...`.
5. Runs integration tests with `go test -tags=integration -v ./...`.
6. Builds the backend with `go build -v ./...`.

The CI database is temporary and is separate from the PostgreSQL instance in the Kubernetes cluster.

### 12.3 Docker build and GitOps update job

The `docker` job depends on the successful completion of `backend-tests`.

It builds the image using `application/backend-go/Dockerfile`. The Dockerfile uses a multi-stage build:

- A Chainguard Go image compiles a static Go binary.
- A Chainguard static image runs the compiled binary.

For a push event, the workflow authenticates to GHCR using `GITHUB_TOKEN`, publishes two tags, and updates `kubernetes/application/deployment.yaml` to the commit-SHA image:

- `ghcr.io/devchakib-eng/cloud-native-platform:latest`
- `ghcr.io/devchakib-eng/cloud-native-platform:<commit-sha>`

It then commits and pushes the manifest update to `main` as `github-actions[bot]`. Argo CD detects the changed manifest under `kubernetes/` and reconciles the Deployment.

For a pull-request event, the image is built but not pushed, and the GitOps manifest is not updated.

This means the repository already contains an automated CI/CD path for backend changes. A documentation-only change does not match the workflow's path filters and does not trigger this pipeline.

## 13. Troubleshooting

### PostgreSQL PVC is Pending

Check the claim, StorageClass and events:

```bash
kubectl get pvc -n cloud-platform
kubectl get storageclass csi-hostpath-wffc -o yaml
kubectl get events -n cloud-platform --sort-by=.metadata.creationTimestamp
```

Confirm that the CSI Hostpath driver is installed and healthy, and that the StorageClass provisioner name matches the installed driver.

### PostgreSQL Pod is not Ready

```bash
kubectl describe pod postgres-0 -n cloud-platform
kubectl logs postgres-0 -n cloud-platform
```

Check the Secret keys, PVC binding and volume mount.

### Backend Pods fail to start

```bash
kubectl describe deployment cloud-native-platform -n cloud-platform
kubectl logs deployment/cloud-native-platform -n cloud-platform
kubectl describe secret postgres-credentials -n cloud-platform
```

The backend requires all five PostgreSQL environment variables and a successful database ping before its HTTP server starts.

### Readiness fails but liveness succeeds

This indicates that the HTTP process is responding to the health endpoint while the readiness check cannot successfully ping PostgreSQL. Check the PostgreSQL Service, Pod, credentials and database connectivity.

### Visitor endpoints return database errors

Confirm that the `visitors` table exists. The application does not run the SQL migration automatically at startup.

### Monitoring PVCs remain Pending

Check that Longhorn is installed and healthy and that the `longhorn` StorageClass exists:

```bash
kubectl get storageclass longhorn
kubectl get pvc -n monitoring
kubectl get events -n monitoring --sort-by=.metadata.creationTimestamp
```

### Gateway resources are not accepted

Check that the Gateway API CRDs and Envoy Gateway CRDs exist, then inspect the child Applications and Gateway resources:

```bash
kubectl get crd | grep gateway
kubectl get applications -n argocd
kubectl get gatewayclass
kubectl get gateway -n cloud-platform
kubectl get httproute -n cloud-platform
```

### SealedSecret is not producing a Secret

Check that the Sealed Secrets controller is installed and healthy, and that the SealedSecret is in the namespace for which it was sealed:

```bash
kubectl get pods -A | grep -i sealed
kubectl get sealedsecrets -A
kubectl describe sealedsecret ngrok-credentials -n ngrok-system
```

For Discord, inspect `discord-webhook` in namespace `monitoring`. Do not display the decrypted Secret data.

### Argo CD reports OutOfSync or Degraded

```bash
kubectl get applications -n argocd
kubectl describe application cloud-native-platform -n argocd
```

Inspect the relevant child Application as well as the root Application. Each child Application has its own source path, destination namespace and sync policy.

## 14. Operational notes and limitations

- PostgreSQL intentionally remains on CSI Hostpath using `csi-hostpath-wffc`; it is not migrated to Longhorn by this guide.
- PostgreSQL is a single-replica StatefulSet. The current Hostpath configuration is lab-oriented and does not provide database high availability.
- The PostgreSQL StorageClass uses `reclaimPolicy: Delete`. Protect the database with a tested backup and restore procedure before deleting PVCs or changing storage.
- Longhorn is used by the monitoring stack, not by the PostgreSQL StatefulSet.
- The Sealed Secrets controller, CSI Hostpath driver, Longhorn and Gateway API CRDs are prerequisites; their installation is not fully defined by this repository.
- The root Argo CD Application enables automated sync and disables pruning. It does not explicitly enable self-heal. Child Applications have separate policies.
- The backend migration is a manual database operation; the CI workflow runs it only against its temporary test database.
- The backend Deployment uses four replicas. PostgreSQL uses one replica.
- The ngrok agent and Envoy proxy workloads are configured to run on `k8sworker1`.
- The repository's ngrok agent image currently uses the `latest` tag. Consider pinning it to a tested version for reproducible deployments.
- The ngrok upstream URL contains the Envoy Gateway Service DNS name generated for the current Gateway. Recheck it if the Gateway name or generated Service changes.
- The CI workflow updates the backend image reference automatically after successful pushes to `main` that match its path filters.
- This guide describes the repository configuration. Cluster-specific IP addresses, node capacity, credentials and runtime state should be verified in the target environment rather than copied blindly.
