# k8s-finops-xray (`kubectl-xray`)

[![CI](https://github.com/clearspan-engineering/k8s-finops-xray/actions/workflows/ci.yml/badge.svg)](https://github.com/clearspan-engineering/k8s-finops-xray/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)

> **Zero-install, read-only Kubernetes FinOps & Cluster Rightsizing auditor.**  
> Get a 60-second executive FinOps scorecard, estimated monthly waste breakdown, and autoscaler readiness report from any live cluster (`kubectl`) or air-gapped JSON snapshot—with **zero in-cluster agents**, **zero CRDs**, and **zero third-party Go dependencies**.

Built and maintained by **Clearspan Engineering** ([clearspanengineering.com](https://clearspanengineering.com)).

---

## System Context (C4 Level 1)

```mermaid
flowchart LR
    Operator["Platform / SRE Engineer<br/>or CI Pipeline"]
    CLI["kubectl-xray<br/>(Zero-Dep Go Binary)"]
    K8S["Kubernetes API Server<br/>(Read-Only via kubectl)"]
    SNAP["Air-Gapped JSON Snapshot<br/>(Scrubbed Offline Export)"]
    OUT["Executive Outputs<br/>Terminal · Markdown · JSON · SARIF"]

    Operator -->|"Runs CLI / CI gate"| CLI
    CLI -->|"Read-only get / top<br/>(Zero Secrets/Writes)"| K8S
    CLI -->|"--snapshot file.json"| SNAP
    CLI -->|"Exit 0 / 1 / 2"| OUT
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for C4 Level 2 (Container), Level 3 (Component), Live vs. Offline sequence diagrams, and the savings deduplication waterfall.

---

## What It Audits (11 Rules)

| Rule ID | Category | What It Detects |
| :--- | :--- | :--- |
| `PACKING-01` | Compute Bin-Packing | Underutilized cluster CPU/Memory allocatable vs. requested capacity (skipped in `-n` mode) |
| `RIGHTSIZE-01` | Workload Rightsizing | Running pods requesting `>=3x` CPU or `>=2.5x` Memory vs. live `metrics-server` usage (including `0m` idle pods) |
| `ARCH-01` | ARM64 / Graviton FinOps | Schedulable non-GPU Linux `amd64` compute eligible for AWS Graviton4 / GCP Axion / Azure Cobalt |
| `NONPROD-01` | Environment Hibernation | Non-prod namespaces (`dev`, `staging`, `qa`, `test`, `sandbox`, `uat`) running 24/7 (word-boundary matched) |
| `STORAGE-01` | Orphaned Storage | Unattached `Bound` PVCs accruing block storage fees (excludes unprovisioned `Pending` PVCs) |
| `KARPENTER-01` | Autoscaler Readiness | Application pods carrying `do-not-disrupt`, `do-not-evict`, or `safe-to-evict: false` annotations |
| `KARPENTER-02` | Autoscaler Readiness | Production multi-replica Deployments & StatefulSets missing a `PodDisruptionBudget` matching pod template labels |
| `KARPENTER-03` | Resilience & Spot Safety | Production single-replica Deployments & StatefulSets vulnerable to Spot reclamation or upgrade drains |
| `REQUESTS-01` | Scheduling Hygiene | Non-DaemonSet application pods missing explicit CPU or Memory requests (including native sidecar initContainers) |
| `KARPENTER-04` | Autoscaler Readiness | Non-DaemonSet application pods using `hostPath` volumes or `hostPort` bindings |
| `FINOPS-01` | FinOps Attribution | Application pods missing cost-center / owner labels for FinOps FOCUS 1.1 chargeback |

---

## Quickstart

### 1. Build or Install

```bash
# Build static binary into ./bin/kubectl-xray
make build

# Or install directly via Go 1.24+
go install github.com/clearspan-engineering/k8s-finops-xray/cmd/kubectl-xray@latest

# Optional: install as a `kubectl xray` plugin
make install PREFIX=/usr/local
```

### 2. Try Instant Demo Mode (Zero Cluster Access)

```bash
./bin/kubectl-xray --demo
./bin/kubectl-xray --demo --format markdown --output xray-report.md
./bin/kubectl-xray --demo --format sarif --output xray.sarif
```

### 3. Audit a Live Cluster (Strictly Read-Only)

Uses your existing `kubectl` auth context (AWS EKS, GCP GKE, Azure AKS, OIDC, Teleport). Apply [deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml) if your security team requires a dedicated least-privilege `ClusterRole` (zero access to `Secrets` or `ConfigMaps`).

```bash
./bin/kubectl-xray --provider aws
./bin/kubectl-xray --context prod-gke-us-central1 --provider gcp --format markdown --output gke-xray.md
./bin/kubectl-xray -n payments --provider azure --fail-on high --min-score 75
```

### 4. Air-Gapped / Offline Snapshot Mode (Security-Scrubbed)

> **Security Note:** Standard `kubectl get pods -o json` includes plaintext `spec.containers[].env` variables. Always strip `env`, `envFrom`, and `managedFields` before sharing a snapshot file outside your environment:

```bash
kubectl get nodes,pods,deployments,statefulsets,pdb,pvc -A -o json \
  | jq 'del(.items[].metadata.managedFields, .items[].spec.containers[]?.env, .items[].spec.containers[]?.envFrom, .items[].spec.initContainers[]?.env, .items[].spec.initContainers[]?.envFrom)' \
  > cluster-snapshot.json

./bin/kubectl-xray --snapshot cluster-snapshot.json --provider aws --format markdown --output xray-report.md
```

*(Note: Offline Kubernetes List snapshots do not include `kubectl top pods` metrics, so `RIGHTSIZE-01` only runs in live mode or with a native `ClusterSnapshot` JSON containing `podUsage`.)*

---

## CLI Reference

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--demo` | `false` | Run against built-in 16-node enterprise fixture |
| `--snapshot <file>` | `""` | Offline Kubernetes List JSON or native `ClusterSnapshot` JSON (capped at 128 MiB) |
| `--context <name>` | active | Kubernetes context to inspect |
| `--kubeconfig <path>` | default | Path to kubeconfig file |
| `--namespace`, `-n` | all | Restrict workload analysis to a single namespace (omits cluster-wide node packing) |
| `--provider` | `aws` | Pricing & autoscaler profile: `aws` (`eks`) \| `gcp` (`gke`) \| `azure` (`aks`) |
| `--format` | `terminal` | Output format: `terminal` \| `markdown` \| `json` \| `sarif` |
| `--output <file>` | stdout | Write report to file (mode `0600`) |
| `--fail-on <sev>` | `""` | Exit `2` if any finding meets/exceeds `critical` \| `high` \| `medium` \| `low` |
| `--min-score <0-100>` | `0` | Exit `2` if ReadinessScore falls below threshold |
| `--no-color` | auto | Disable ANSI color (also honors `NO_COLOR`, `TERM=dumb`, and non-TTY pipes) |
| `--timeout <sec>` | `30` | Timeout in seconds for live `kubectl` collection |
| `--version` | `false` | Print version and exit |

**Exit Codes:** `0` = Pass · `1` = Invalid flags / collection / I/O error · `2` = Policy gate failed (`--fail-on` or `--min-score`).

---

## Security & Governance

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — C4 L1–L3 diagrams & dataflow
- [deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml) — Least-privilege Kubernetes `ClusterRole`
- [SECURITY.md](SECURITY.md) — Vulnerability disclosure & read-only guarantees
- [CONTRIBUTING.md](CONTRIBUTING.md) — Development & PR guidelines
- [CHANGELOG.md](CHANGELOG.md) — Release history
- [LICENSE](LICENSE) — Apache License 2.0

---

### Maintained by [Clearspan Engineering](https://clearspanengineering.com)

Free to self-host under Apache License 2.0 with zero vendor lock-in. Need enterprise deployment, Kubernetes FinOps architecture, custom policy gates, or ongoing platform stewardship? Contact James Greene at [james.greene@clearspanengineering.com](mailto:james.greene@clearspanengineering.com).
