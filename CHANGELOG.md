# Changelog

All notable changes to `k8s-finops-xray` are documented in this file.

## [0.2.0] - 2026-12-11

### Added
- SARIF v2.1.0 output (`--format sarif`) and versioned JSON output (`schemaVersion: "1.0"`).
- CI policy gate flags (`--fail-on`, `--min-score`) returning exit code `2` on threshold violations, plus `-n` shorthand for `--namespace`.
- Auto-detection of `NO_COLOR`, `TERM=dumb`, and non-TTY stdout.
- `StatefulSet` coverage in `KARPENTER-02` and `KARPENTER-03`, `InitContainers` + native sidecar request accounting, and `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` detection in `KARPENTER-01`.
- Cloud-provider-tailored recommendations (`aws`/`eks`, `gcp`/`gke`, `azure`/`aks`) and explicit savings deduplication waterfall notes.
- C4 architecture diagrams ([docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)), least-privilege RBAC ([deploy/rbac-readonly.yaml](deploy/rbac-readonly.yaml)), `SECURITY.md`, `CONTRIBUTING.md`, full Apache 2.0 `LICENSE`, and comprehensive unit tests across all packages.

### Fixed
- Single-namespace (`--namespace`) scans no longer divide one namespace's requests by cluster-wide node capacity.
- Word-boundary matching in `NONPROD-01` avoids misclassifying production namespaces (`backstage`, `device-gateway`, `attestation`).
- Excluded Windows, GPU, and cordoned nodes from ARM64 (`ARCH-01`) savings; excluded `Pending` PVCs from `STORAGE-01`; excluded `DaemonSet` pods from `KARPENTER-04`/`REQUESTS-01`/`FINOPS-01`; deduplicated `KARPENTER-04` affected pod counts.
- Bounded snapshot & `kubectl` reads (128 MiB cap), sanitized ANSI/Markdown output, rejected `NaN`/`Inf`/negative quantities, used `filepath.Base` for snapshot `ClusterName`, enforced `0600` output files, and fixed `-snapshot` `--help` formatting and footer binary name.

## [0.1.0] - 2026-12-11
- Initial release with 11 FinOps & Karpenter readiness checks across live, snapshot, and demo modes.
