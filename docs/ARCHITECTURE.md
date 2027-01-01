# Architecture — `k8s-finops-xray`

This document describes the architecture of `k8s-finops-xray` (`kubectl-xray`) using C4 model views (Context, Container, Component) and runtime dataflow diagrams.

---

## C4 Level 1: System Context

```mermaid
flowchart LR
    subgraph Users["Operators & Automation"]
        SRE["SRE / Platform Engineer"]
        CI["CI / GitHub Actions<br/>(Policy Gate / SARIF)"]
    end

    XRAY["kubectl-xray<br/>Read-Only FinOps Auditor"]

    subgraph External["External Systems"]
        K8S["Kubernetes API Server<br/>(EKS / GKE / AKS / Bare-Metal)"]
        MS["metrics-server<br/>(Optional Live Usage)"]
        SNAP["Offline JSON Snapshot<br/>(Air-Gapped Cluster Export)"]
        REPORTS["Report Consumers<br/>(Terminal / Markdown / JSON / SARIF)"]
    end

    SRE -->|"Runs interactive audit"| XRAY
    CI -->|"Runs scheduled / PR gate"| XRAY
    XRAY -->|"Read-only kubectl get"| K8S
    XRAY -->|"Best-effort kubectl top"| MS
    XRAY -->|"Bounded file read (<=128 MiB)"| SNAP
    XRAY -->|"Sanitized outputs & exit codes"| REPORTS
```

---

## C4 Level 2: Container & Package Architecture

`kubectl-xray` compiles into a **single static Go binary** (`CGO_ENABLED=0`, zero external dependencies) organized into four strictly acyclic packages:

```mermaid
flowchart TD
    subgraph Binary["Single Static Binary: kubectl-xray (Go 1.24 stdlib)"]
        CMD["cmd/kubectl-xray<br/>CLI Flag Validation · TTY/NO_COLOR · Exit Codes (0/1/2)"]
        K8SPKG["internal/k8s<br/>Collector · Snapshot Loader · Quantity Parser · Demo Fixture"]
        ANALYZER["internal/analyzer<br/>11 FinOps & Readiness Rules · Provider Pricing · Deduplication Cap"]
        REPORT["internal/report<br/>Terminal · Markdown · JSON (v1.0) · SARIF v2.1.0 · Output Sanitizer"]
    end

    CMD -->|"CollectLive / LoadSnapshotFile / Demo"| K8SPKG
    K8SPKG -->|"ClusterSnapshot"| CMD
    CMD -->|"Analyze(snap, pricing)"| ANALYZER
    ANALYZER -->|"Report"| CMD
    CMD -->|"Render*"| REPORT
```

---

## C4 Level 3: Rule Evaluation & Savings Deduplication Pipeline

```mermaid
flowchart LR
    SNAP["ClusterSnapshot<br/>(Nodes, Pods, Deployments,<br/>StatefulSets, PDBs, PVCs, Usage)"]

    subgraph Normalize["1. Normalization & Scoping"]
        NS["Namespace Filter<br/>(Skips cluster packing if -n set)"]
        POD["Effective Pod Requests<br/>max(containers+sidecars, init)"]
        NODE["Node Classifier<br/>(Excludes Windows/GPU/Cordoned<br/>from ARM64 savings)"]
    end

    subgraph Rules["2. 11 Rule Evaluators"]
        COST["Cost Levers<br/>PACKING-01 · RIGHTSIZE-01<br/>ARCH-01 · NONPROD-01 · STORAGE-01"]
        OPS["Autoscaler & Hygiene<br/>KARPENTER-01..04<br/>REQUESTS-01 · FINOPS-01"]
    end

    subgraph Score["3. Deduplication & Scoring"]
        CAP["Compute Savings Cap<br/>min(sum(computeLevers), 62% run-rate)<br/>+ 100% Orphaned Bound Storage"]
        GRADE["Readiness Score (10–100)<br/>& Grade (A–F)"]
    end

    SNAP --> Normalize
    Normalize --> Rules
    COST --> CAP
    Rules --> GRADE
```

---

## Live vs. Offline Collection Sequence

```mermaid
sequenceDiagram
    participant U as Operator / CI
    participant CLI as cmd/kubectl-xray
    participant COL as internal/k8s
    participant K as kubectl subprocess
    participant AN as internal/analyzer

    U->>CLI: kubectl-xray --provider aws --format markdown
    CLI->>CLI: Fail-fast validate flags, provider, format, namespace
    alt Live Mode
        CLI->>COL: CollectLive(ctx, opts)
        COL->>K: kubectl config current-context
        COL->>K: kubectl get nodes -o json (<=128 MiB cap)
        COL->>K: kubectl get pods,deployments,statefulsets,pdb,pvc -o json
        COL->>K: kubectl top pods --no-headers (best effort)
        alt metrics-server unavailable
            K-->>COL: error
            COL->>COL: Record CollectionWarning (RIGHTSIZE-01 skipped)
        end
    else Offline Snapshot Mode
        CLI->>COL: LoadSnapshotFile(path) (regular file, <=128 MiB)
        COL-->>CLI: ClusterSnapshot (ClusterName = basename)
    end
    CLI->>AN: Analyze(snap, pricing, version)
    AN-->>CLI: Report (SchemaVersion 1.0)
    CLI-->>U: Sanitized Terminal / MD / JSON / SARIF + Exit Code (0/2)
```

---

## Architecture Decision Records (Summary)

1. **Zero-Dependency Go Stdlib + `kubectl` Subprocess:** Delegating Kubernetes transport to `kubectl` automatically inherits AWS EKS (`aws eks get-token`), GCP GKE (`gke-gcloud-auth-plugin`), Azure AKS (`kubelogin`), OIDC, and Teleport exec auth plugins without shipping ~60 MB of `client-go` transitive dependencies.
2. **Read-Only Security Boundary:** The binary never requests `Secrets` or `ConfigMaps` and never executes mutating verbs. All `--context`, `--kubeconfig`, and `--namespace` values are validated and passed using `--flag=value` syntax directly to `exec.CommandContext` (no shell).
3. **Deduplicated Savings Cap:** Individual compute levers (bin-packing, rightsizing, ARM64, non-prod hibernation) overlap if applied simultaneously; capping aggregate compute savings at 62% of monthly compute run-rate plus 100% of orphaned storage prevents inflated executive projections.
