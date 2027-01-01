# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :---: |
| `0.2.x` | Yes |
| `< 0.2.0` | No |

## Security Guarantees

- **Strictly Read-Only:** `kubectl-xray` only invokes `kubectl config current-context`, `kubectl get`, and optional `kubectl top pods`. It never writes, patches, or deletes Kubernetes objects.
- **No Secret Access:** See [deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml). The tool does not read `Secrets` or `ConfigMaps`.
- **Bounded Ingestion:** Offline snapshots and `kubectl` JSON streams are capped at 128 MiB to prevent OOM DoS.
- **Sanitized Output:** Untrusted Kubernetes resource names are stripped of ANSI escape sequences and Markdown backticks before rendering.
- **Offline Snapshot Hygiene:** When exporting snapshots with `kubectl get pods -A -o json`, always strip `spec.containers[].env` and `managedFields` (see [README.md](README.md)) before transferring files outside your cluster.

## Reporting a Vulnerability

Please report security issues privately to **james.greene@clearspanengineering.com** with `[SECURITY] k8s-finops-xray` in the subject line. Do not open public GitHub issues for undisclosed vulnerabilities. We aim to acknowledge reports within 48 hours.
