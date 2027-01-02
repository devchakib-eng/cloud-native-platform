# Cloud Native Platform

A cloud-native application platform built on Kubernetes, combining GitOps, container orchestration, persistent storage, observability, and automated CI/CD.

This project demonstrates how to design, deploy, and operate a Kubernetes-based platform using open-source DevOps and cloud-native technologies.

## Architecture Overview

The platform runs a Go backend application connected to PostgreSQL and is managed through GitOps with Argo CD.

External traffic is routed through an Envoy Gateway using the Kubernetes Gateway API, with ngrok providing external access.

Monitoring and persistent storage are provided by Prometheus, Grafana, Alertmanager, and Longhorn.

## Technology Stack

| Category | Technologies |
|---|---|
| Container Orchestration | Kubernetes, containerd |
| GitOps | Argo CD |
| Backend | Go |
| Database | PostgreSQL |
| Networking | Envoy Gateway, Gateway API, ngrok |
| Persistent Storage | Longhorn, CSI Hostpath |
| Monitoring | Prometheus, Grafana, Alertmanager |
| Metrics | Node Exporter, Metrics Server |
| Secrets Management | Sealed Secrets |
| CI/CD | GitHub Actions, GitHub Container Registry |
| Infrastructure | Linux, KVM, QEMU, libvirt |

## Platform Components

- **Kubernetes:** Runs and orchestrates the application workloads.
- **Argo CD:** Continuously reconciles the cluster state with the Git repository.
- **Go Backend:** Provides REST API endpoints and application functionality.
- **PostgreSQL:** Stores application data.
- **Envoy Gateway:** Handles external HTTP traffic through Gateway API resources.
- **ngrok:** Provides external access to the platform.
- **Longhorn:** Provides distributed persistent storage for monitoring components.
- **Prometheus and Grafana:** Collect and visualize infrastructure and application metrics.
- **Alertmanager:** Handles monitoring alerts and Discord notifications.
- **Sealed Secrets:** Manages encrypted Kubernetes secrets in Git.
- **GitHub Actions:** Automates testing, container image publishing, and deployment updates.

## Repository Structure

```text
cloud-native-platform/
├── application/
│   └── backend-go/
├── gitops/
├── kubernetes/
├── docs/
│   └── installation/
│       └── README.md
└── .github/
    └── workflows/
```

## Documentation

For detailed instructions covering prerequisites, installation, deployment, architecture, configuration, and troubleshooting, see:

**[Installation and Deployment Guide](docs/installation/README.md)**

## CI/CD Workflow

The GitHub Actions pipeline automates the backend delivery process:

1. Detects relevant backend changes.
2. Starts a PostgreSQL service for testing.
3. Runs database migrations and automated tests.
4. Builds the Go application.
5. Builds and publishes the container image to GitHub Container Registry.
6. Updates the Kubernetes deployment image reference.
7. Allows Argo CD to reconcile the updated Git repository state.

## GitOps Deployment

Argo CD monitors the Git repository and manages the deployment of Kubernetes resources.

Changes committed to the repository become the desired state of the platform and are reconciled by Argo CD according to each application's synchronization configuration.

## Project Goals

This project is designed to demonstrate practical knowledge of:

- Kubernetes cluster administration.
- GitOps-based application delivery.
- Containerized application development.
- CI/CD automation.
- Persistent storage management.
- Kubernetes networking and traffic routing.
- Monitoring, observability, and alerting.
- Secrets management.
- Cloud-native infrastructure operations.

## License

This project is intended for learning, experimentation, and demonstration purposes.