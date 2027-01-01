package analyzer

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/k8s"
)

type Severity string

const (
	SeverityCritical Severity = "CRITICAL"
	SeverityHigh     Severity = "HIGH"
	SeverityMedium   Severity = "MEDIUM"
	SeverityLow      Severity = "LOW"
)

// ReportSchemaVersion identifies the JSON output contract version.
const ReportSchemaVersion = "1.0"

type Finding struct {
	ID                  string   `json:"id"`
	Category            string   `json:"category"`
	Severity            Severity `json:"severity"`
	Title               string   `json:"title"`
	Detail              string   `json:"detail"`
	Recommendation      string   `json:"recommendation"`
	AffectedResources   []string `json:"affectedResources,omitempty"`
	EstMonthlySavingUSD float64  `json:"estMonthlySavingUsd"`
}

type ClusterSummary struct {
	ClusterName            string   `json:"clusterName"`
	Source                 string   `json:"source"`
	Provider               string   `json:"provider"`
	NamespaceScope         string   `json:"namespaceScope,omitempty"`
	NodeCount              int      `json:"nodeCount"`
	X86NodeCount           int      `json:"x86NodeCount"`
	ARM64NodeCount         int      `json:"arm64NodeCount"`
	RunningPodCount        int      `json:"runningPodCount"`
	PendingPodCount        int      `json:"pendingPodCount,omitempty"`
	DeploymentCount        int      `json:"deploymentCount"`
	StatefulSetCount       int      `json:"statefulSetCount"`
	PVCCount               int      `json:"pvcCount"`
	AllocatableCPUCores    float64  `json:"allocatableCpuCores"`
	AllocatableMemGiB      float64  `json:"allocatableMemGib"`
	RequestedCPUCores      float64  `json:"requestedCpuCores"`
	RequestedMemGiB        float64  `json:"requestedMemGib"`
	UsedCPUCores           float64  `json:"usedCpuCores"`
	UsedMemGiB             float64  `json:"usedMemGib"`
	HasLiveUsageMetrics    bool     `json:"hasLiveUsageMetrics"`
	CPUPackingPct          float64  `json:"cpuPackingPct"`
	MemPackingPct          float64  `json:"memPackingPct"`
	EstMonthlyComputeUSD   float64  `json:"estMonthlyComputeUsd"`
	EstMonthlyStorageUSD   float64  `json:"estMonthlyStorageUsd"`
	EstMonthlySavingLowUSD float64  `json:"estMonthlySavingLowUsd"`
	EstMonthlySavingMaxUSD float64  `json:"estMonthlySavingMaxUsd"`
	EstAnnualSavingMaxUSD  float64  `json:"estAnnualSavingMaxUsd"`
	SavingsWaterfallNote   string   `json:"savingsWaterfallNote,omitempty"`
	Warnings               []string `json:"warnings,omitempty"`
	ReadinessScore         int      `json:"readinessScore"`
	ReadinessGrade         string   `json:"readinessGrade"`
}

type Report struct {
	SchemaVersion string         `json:"schemaVersion"`
	ToolVersion   string         `json:"toolVersion"`
	GeneratedAt   string         `json:"generatedAt"`
	Pricing       PricingProfile `json:"pricing"`
	Summary       ClusterSummary `json:"summary"`
	Findings      []Finding      `json:"findings"`
}

var systemNamespaces = map[string]bool{
	"kube-system":                   true,
	"kube-public":                   true,
	"kube-node-lease":               true,
	"cert-manager":                  true,
	"karpenter":                     true,
	"cilium-system":                 true,
	"monitoring":                    true,
	"logging":                       true,
	"istio-system":                  true,
	"argocd":                        true,
	"flux-system":                   true,
	"ingress-nginx":                 true,
	"datadog":                       true,
	"calico-system":                 true,
	"falco":                         true,
	"kyverno":                       true,
	"amazon-cloudwatch":             true,
	"opentelemetry-operator-system": true,
}

var costAttributionKeys = []string{
	"cost-center",
	"cost_center",
	"finops/cost-center",
	"clearspan.dev/cost-center",
	"owner",
	"team",
	"app.kubernetes.io/part-of",
}

var nonProdTokens = map[string]bool{
	"dev":     true,
	"develop": true,
	"staging": true,
	"stage":   true,
	"qa":      true,
	"test":    true,
	"testing": true,
	"sandbox": true,
	"preview": true,
	"uat":     true,
	"nonprod": true,
}

// isNonProdNamespace uses segment boundaries (-, _, .) rather than raw substring checks
// so production namespaces like "backstage", "device-gateway", or "attestation" are not misclassified.
func isNonProdNamespace(ns string) bool {
	parts := strings.FieldsFunc(strings.ToLower(ns), func(r rune) bool {
		return r == '-' || r == '_' || r == '.'
	})
	for _, seg := range parts {
		if nonProdTokens[seg] {
			return true
		}
	}
	return false
}

func isDaemonSetOwned(meta k8s.ObjectMeta) bool {
	for _, ref := range meta.OwnerReferences {
		if strings.EqualFold(ref.Kind, "DaemonSet") {
			return true
		}
	}
	return false
}

func hasCostAttribution(labels map[string]string) bool {
	if len(labels) == 0 {
		return false
	}
	for _, k := range costAttributionKeys {
		if strings.TrimSpace(labels[k]) != "" {
			return true
		}
	}
	return false
}

func selectorMatchesLabels(pdbSel *k8s.LabelSelector, podLabels map[string]string) bool {
	if pdbSel == nil || len(pdbSel.MatchLabels) == 0 || len(podLabels) == 0 {
		return false
	}
	for k, v := range pdbSel.MatchLabels {
		if podLabels[k] != v {
			return false
		}
	}
	return true
}

func effectivePodRequests(spec k8s.PodSpec) (cpuCores, memGiB float64, missingReq bool) {
	var sumCPU, sumMem float64
	for _, c := range spec.Containers {
		cCPU, _ := k8s.ParseCPUCores(c.Resources.Requests["cpu"])
		cMem, _ := k8s.ParseBytesGiB(c.Resources.Requests["memory"])
		if cCPU == 0 || cMem == 0 {
			missingReq = true
		}
		sumCPU += cCPU
		sumMem += cMem
	}

	var maxInitCPU, maxInitMem float64
	for _, ic := range spec.InitContainers {
		cCPU, _ := k8s.ParseCPUCores(ic.Resources.Requests["cpu"])
		cMem, _ := k8s.ParseBytesGiB(ic.Resources.Requests["memory"])
		if strings.EqualFold(ic.RestartPolicy, "Always") {
			if cCPU == 0 || cMem == 0 {
				missingReq = true
			}
			sumCPU += cCPU
			sumMem += cMem
		} else {
			if cCPU > maxInitCPU {
				maxInitCPU = cCPU
			}
			if cMem > maxInitMem {
				maxInitMem = cMem
			}
		}
	}

	return math.Max(sumCPU, maxInitCPU), math.Max(sumMem, maxInitMem), missingReq
}

func nodeHasGPU(n k8s.Node) bool {
	for k, v := range n.Status.Allocatable {
		if strings.Contains(strings.ToLower(k), "gpu") && strings.TrimSpace(v) != "" && strings.TrimSpace(v) != "0" {
			return true
		}
	}
	return false
}

func providerAutoscalerAdvice(provider string) (autoscaler, armFamily string) {
	switch strings.ToLower(provider) {
	case "gcp":
		return "GKE Node Auto-Provisioning (NAP) or Autopilot", "GCP Axion (Tau T2A/C4A) ARM64"
	case "azure":
		return "AKS Node Autoprovisioning (NAP / Karpenter)", "Azure Cobalt (Dpsv5/Epsv5) ARM64"
	default:
		return "Karpenter v1 (`consolidationPolicy: WhenEmptyOrUnderutilized`)", "AWS Graviton4 ARM64"
	}
}

// SeverityRank maps a Severity string to a numeric rank (lower is more severe).
func SeverityRank(s Severity) int {
	switch s {
	case SeverityCritical:
		return 0
	case SeverityHigh:
		return 1
	case SeverityMedium:
		return 2
	default:
		return 3
	}
}

// ParseSeverity parses a CLI severity threshold (critical|high|medium|low).
func ParseSeverity(raw string) (Severity, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical":
		return SeverityCritical, nil
	case "high":
		return SeverityHigh, nil
	case "medium":
		return SeverityMedium, nil
	case "low":
		return SeverityLow, nil
	default:
		return "", fmt.Errorf("invalid severity %q (expected critical, high, medium, or low)", raw)
	}
}

// Analyze inspects a ClusterSnapshot and produces a structured FinOps & Cluster Rightsizing X-Ray Report.
func Analyze(snap *k8s.ClusterSnapshot, pricing PricingProfile, version string) Report {
	summary := ClusterSummary{
		ClusterName:      snap.ClusterName,
		Source:           snap.Source,
		Provider:         pricing.Provider,
		NamespaceScope:   snap.NamespaceScope,
		NodeCount:        len(snap.Nodes),
		DeploymentCount:  len(snap.Deployments),
		StatefulSetCount: len(snap.StatefulSets),
		PVCCount:         len(snap.PVCs),
		Warnings:         append([]string(nil), snap.CollectionWarnings...),
	}

	if snap.NamespaceScope != "" {
		summary.Warnings = append(summary.Warnings,
			fmt.Sprintf("Namespace-scoped scan (%s): cluster-wide node bin-packing (PACKING-01) and fleet architecture (ARCH-01) checks are omitted to avoid dividing single-namespace requests by whole-cluster capacity.", snap.NamespaceScope))
	}

	var x86EligibleCPU, x86EligibleMem float64
	var x86EligibleNodes int
	for _, n := range snap.Nodes {
		cpu, _ := k8s.ParseCPUCores(n.Status.Allocatable["cpu"])
		mem, _ := k8s.ParseBytesGiB(n.Status.Allocatable["memory"])
		summary.AllocatableCPUCores += cpu
		summary.AllocatableMemGiB += mem

		arch := strings.ToLower(n.Status.NodeInfo.Architecture)
		if arch == "" {
			arch = strings.ToLower(n.Metadata.Labels["kubernetes.io/arch"])
		}
		osName := strings.ToLower(n.Status.NodeInfo.OperatingSystem)
		if osName == "" {
			osName = strings.ToLower(n.Metadata.Labels["kubernetes.io/os"])
		}

		switch arch {
		case "arm64", "aarch64":
			summary.ARM64NodeCount++
		case "amd64", "x86_64":
			summary.X86NodeCount++
			if osName != "windows" && !n.Spec.Unschedulable && !nodeHasGPU(n) {
				x86EligibleNodes++
				x86EligibleCPU += cpu
				x86EligibleMem += mem
			}
		}
	}

	mountedPVCs := map[string]bool{}
	var (
		missingReqPods      []string
		overProvisionedPods []string
		doNotDisruptPods    []string
		hostPinnedPods      []string
		unlabeledPods       []string
		overProvCPU         float64
		overProvMem         float64
		nonProdReqCPU       float64
		nonProdReqMem       float64
		nonProdNamespaces   = map[string]bool{}
	)

	for _, p := range snap.Pods {
		if p.Status.Phase == "Pending" {
			summary.PendingPodCount++
			for _, v := range p.Spec.Volumes {
				if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName != "" {
					mountedPVCs[p.Metadata.Namespace+"/"+v.PersistentVolumeClaim.ClaimName] = true
				}
			}
			continue
		}
		if p.Status.Phase != "" && p.Status.Phase != "Running" {
			continue
		}
		summary.RunningPodCount++

		podKey := p.Metadata.Namespace + "/" + p.Metadata.Name
		isSystem := systemNamespaces[p.Metadata.Namespace]
		isDaemon := isDaemonSetOwned(p.Metadata)

		for _, v := range p.Spec.Volumes {
			if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName != "" {
				mountedPVCs[p.Metadata.Namespace+"/"+v.PersistentVolumeClaim.ClaimName] = true
			}
			if v.HostPath != nil && !isSystem && !isDaemon {
				hostPinnedPods = append(hostPinnedPods, podKey)
			}
		}

		if !isSystem && (p.Metadata.Annotations["karpenter.sh/do-not-disrupt"] == "true" ||
			p.Metadata.Annotations["karpenter.sh/do-not-evict"] == "true" ||
			p.Metadata.Annotations["cluster-autoscaler.kubernetes.io/safe-to-evict"] == "false") {
			doNotDisruptPods = append(doNotDisruptPods, podKey)
		}

		if !isSystem && !isDaemon && !hasCostAttribution(p.Metadata.Labels) {
			unlabeledPods = append(unlabeledPods, podKey)
		}

		for _, c := range p.Spec.Containers {
			for _, port := range c.Ports {
				if port.HostPort > 0 && !isSystem && !isDaemon {
					hostPinnedPods = append(hostPinnedPods, podKey)
				}
			}
		}

		podReqCPU, podReqMem, missingReq := effectivePodRequests(p.Spec)
		if missingReq && !isSystem && !isDaemon {
			missingReqPods = append(missingReqPods, podKey)
		}

		summary.RequestedCPUCores += podReqCPU
		summary.RequestedMemGiB += podReqMem

		if isNonProdNamespace(p.Metadata.Namespace) {
			nonProdNamespaces[p.Metadata.Namespace] = true
			nonProdReqCPU += podReqCPU
			nonProdReqMem += podReqMem
		}

		if usage, ok := snap.PodUsage[podKey]; ok {
			summary.HasLiveUsageMetrics = true
			summary.UsedCPUCores += usage.CPUCores
			summary.UsedMemGiB += usage.MemoryGiB

			cpuSlack := 0.0
			if podReqCPU >= 0.5 && (usage.CPUCores == 0 || podReqCPU/usage.CPUCores >= 3.0) {
				target := math.Max(0.05, usage.CPUCores*1.5)
				cpuSlack = math.Max(0, podReqCPU-target)
			}
			memSlack := 0.0
			if podReqMem >= 1.0 && (usage.MemoryGiB == 0 || podReqMem/usage.MemoryGiB >= 2.5) {
				target := math.Max(0.125, usage.MemoryGiB*1.4)
				memSlack = math.Max(0, podReqMem-target)
			}
			if cpuSlack > 0 || memSlack > 0 {
				overProvisionedPods = append(overProvisionedPods, podKey)
				overProvCPU += cpuSlack
				overProvMem += memSlack
			}
		}
	}

	if snap.NamespaceScope == "" {
		if summary.AllocatableCPUCores > 0 {
			summary.CPUPackingPct = round1((summary.RequestedCPUCores / summary.AllocatableCPUCores) * 100)
		}
		if summary.AllocatableMemGiB > 0 {
			summary.MemPackingPct = round1((summary.RequestedMemGiB / summary.AllocatableMemGiB) * 100)
		}
		summary.EstMonthlyComputeUSD = round2(pricing.MonthlyComputeUSD(summary.AllocatableCPUCores, summary.AllocatableMemGiB))
	} else {
		summary.EstMonthlyComputeUSD = round2(pricing.MonthlyComputeUSD(summary.RequestedCPUCores, summary.RequestedMemGiB))
	}

	var (
		orphanedPVCs    []string
		orphanedStorage float64
		totalStorageGiB float64
	)
	for _, pvc := range snap.PVCs {
		if pvc.Status.Phase != "" && pvc.Status.Phase != "Bound" {
			continue
		}
		qty := pvc.Status.Capacity["storage"]
		if qty == "" {
			qty = pvc.Spec.Resources.Requests["storage"]
		}
		gib, _ := k8s.ParseBytesGiB(qty)
		totalStorageGiB += gib

		key := pvc.Metadata.Namespace + "/" + pvc.Metadata.Name
		if !mountedPVCs[key] {
			orphanedPVCs = append(orphanedPVCs, fmt.Sprintf("%s (%.0f GiB)", key, gib))
			orphanedStorage += gib
		}
	}
	summary.EstMonthlyStorageUSD = round2(totalStorageGiB * pricing.StorageGiBMo)

	var (
		missingPDBWorkloads []string
		singleReplicaProd   []string
	)
	checkWorkload := func(kind, ns, name string, replicasPtr *int32, templateLabels map[string]string, selector *k8s.LabelSelector) {
		if systemNamespaces[ns] {
			return
		}
		replicas := int32(1)
		if replicasPtr != nil {
			replicas = *replicasPtr
		}
		if replicas == 0 {
			return
		}
		wlKey := ns + "/" + name
		if kind == "StatefulSet" {
			wlKey = "sts/" + wlKey
		}

		if replicas == 1 && !isNonProdNamespace(ns) {
			singleReplicaProd = append(singleReplicaProd, wlKey)
		}

		if replicas >= 2 && !isNonProdNamespace(ns) {
			podLabels := templateLabels
			if len(podLabels) == 0 && selector != nil {
				podLabels = selector.MatchLabels
			}
			hasPDB := false
			for _, pdb := range snap.PDBs {
				if pdb.Metadata.Namespace == ns && selectorMatchesLabels(pdb.Spec.Selector, podLabels) {
					hasPDB = true
					break
				}
			}
			if !hasPDB {
				missingPDBWorkloads = append(missingPDBWorkloads, fmt.Sprintf("%s (%d replicas)", wlKey, replicas))
			}
		}
	}

	for _, dep := range snap.Deployments {
		checkWorkload("Deployment", dep.Metadata.Namespace, dep.Metadata.Name, dep.Spec.Replicas, dep.Spec.Template.Metadata.Labels, dep.Spec.Selector)
	}
	for _, sts := range snap.StatefulSets {
		checkWorkload("StatefulSet", sts.Metadata.Namespace, sts.Metadata.Name, sts.Spec.Replicas, sts.Spec.Template.Metadata.Labels, sts.Spec.Selector)
	}

	autoscalerName, armFamilyName := providerAutoscalerAdvice(pricing.Provider)
	findings := []Finding{}

	if snap.NamespaceScope == "" && summary.NodeCount > 0 && (summary.CPUPackingPct < 60 || summary.MemPackingPct < 60) {
		targetCPU := summary.RequestedCPUCores / 0.75
		targetMem := summary.RequestedMemGiB / 0.75
		excessCPU := math.Max(0, summary.AllocatableCPUCores-targetCPU)
		excessMem := math.Max(0, summary.AllocatableMemGiB-targetMem)
		idleSaving := round2(pricing.MonthlyComputeUSD(excessCPU, excessMem))

		sev := SeverityMedium
		if summary.CPUPackingPct < 45 || summary.MemPackingPct < 45 {
			sev = SeverityCritical
		} else if summary.CPUPackingPct < 55 || summary.MemPackingPct < 55 {
			sev = SeverityHigh
		}

		findings = append(findings, Finding{
			ID:       "PACKING-01",
			Category: "Compute Bin-Packing",
			Severity: sev,
			Title:    fmt.Sprintf("Underutilized cluster capacity (%.1f%% CPU / %.1f%% Mem requested)", summary.CPUPackingPct, summary.MemPackingPct),
			Detail: fmt.Sprintf(
				"Cluster allocates %.1f vCPU and %.0f GiB RAM across %d nodes, but running pods request only %.1f vCPU and %.0f GiB. Static node groups leave significant paid headroom idle.",
				summary.AllocatableCPUCores, summary.AllocatableMemGiB, summary.NodeCount,
				summary.RequestedCPUCores, summary.RequestedMemGiB,
			),
			Recommendation:      fmt.Sprintf("Adopt %s to consolidate static node groups and bin-pack clusters toward 75–85%%.", autoscalerName),
			EstMonthlySavingUSD: idleSaving,
		})
	}

	if len(overProvisionedPods) > 0 {
		rightsizeSaving := round2(pricing.MonthlyComputeUSD(overProvCPU, overProvMem))
		findings = append(findings, Finding{
			ID:                  "RIGHTSIZE-01",
			Category:            "Workload Rightsizing",
			Severity:            SeverityHigh,
			Title:               fmt.Sprintf("%d running pods are heavily over-provisioned vs. live CPU/memory usage", len(overProvisionedPods)),
			Detail:              fmt.Sprintf("Point-in-time live metrics indicate %.1f vCPU and %.1f GiB of recoverable request slack even after keeping 40–50%% burst headroom. Validate against 7–14 day P95 utilization before applying.", overProvCPU, overProvMem),
			Recommendation:      fmt.Sprintf("Run VPA in recommendation mode or Goldilocks to tighten pod requests so %s can schedule workloads onto smaller instances.", autoscalerName),
			AffectedResources:   truncateList(overProvisionedPods, 8),
			EstMonthlySavingUSD: rightsizeSaving,
		})
	}

	if snap.NamespaceScope == "" && x86EligibleNodes > 0 {
		x86Monthly := pricing.MonthlyComputeUSD(x86EligibleCPU, x86EligibleMem)
		armSaving := round2(x86Monthly * 0.20)
		findings = append(findings, Finding{
			ID:                  "ARCH-01",
			Category:            "ARM64 / Graviton FinOps",
			Severity:            SeverityMedium,
			Title:               fmt.Sprintf("%d of %d schedulable Linux nodes run x86_64 (amd64) compute", x86EligibleNodes, summary.NodeCount),
			Detail:              fmt.Sprintf("Migrating stateless amd64 workloads (%.1f vCPU / %.0f GiB across non-GPU Linux nodes) to %s typically yields ~20%% better price-performance.", x86EligibleCPU, x86EligibleMem, armFamilyName),
			Recommendation:      fmt.Sprintf("Enable multi-arch container builds (`linux/amd64,linux/arm64`) in CI and configure %s to prefer ARM64 node pools.", autoscalerName),
			EstMonthlySavingUSD: armSaving,
		})
	}

	if len(nonProdNamespaces) > 0 && (nonProdReqCPU > 0 || nonProdReqMem > 0) {
		nonProdMonthly := pricing.MonthlyComputeUSD(nonProdReqCPU, nonProdReqMem)
		sleepSaving := round2(nonProdMonthly * 0.55)
		nsNames := make([]string, 0, len(nonProdNamespaces))
		for ns := range nonProdNamespaces {
			nsNames = append(nsNames, ns)
		}
		sort.Strings(nsNames)
		findings = append(findings, Finding{
			ID:                  "NONPROD-01",
			Category:            "Environment Hibernation",
			Severity:            SeverityMedium,
			Title:               fmt.Sprintf("Non-production namespaces running %.1f vCPU / %.0f GiB 24/7", nonProdReqCPU, nonProdReqMem),
			Detail:              fmt.Sprintf("Detected active workloads in %s without scale-to-zero hibernation.", strings.Join(nsNames, ", ")),
			Recommendation:      "Schedule off-hours hibernation (nights & weekends) via KEDA Cron scaler or kube-downscaler to cut non-prod compute spend by ~55%.",
			AffectedResources:   nsNames,
			EstMonthlySavingUSD: sleepSaving,
		})
	}

	if len(orphanedPVCs) > 0 {
		storageSaving := round2(orphanedStorage * pricing.StorageGiBMo)
		findings = append(findings, Finding{
			ID:                  "STORAGE-01",
			Category:            "Orphaned Storage",
			Severity:            SeverityHigh,
			Title:               fmt.Sprintf("%d unattached Bound PersistentVolumeClaims wasting %.0f GiB", len(orphanedPVCs), orphanedStorage),
			Detail:              "Bound PVCs not mounted by any Running or Pending pod continue accruing cloud block storage charges every month. Verify none belong to scheduled CronJobs or scaled-to-zero StatefulSets before deletion.",
			Recommendation:      "Snapshot any required compliance data, delete stale PVCs, and set automated retention policies on ephemeral staging environments.",
			AffectedResources:   truncateList(orphanedPVCs, 8),
			EstMonthlySavingUSD: storageSaving,
		})
	}

	if len(doNotDisruptPods) > 0 {
		findings = append(findings, Finding{
			ID:                "KARPENTER-01",
			Category:          "Autoscaler Readiness",
			Severity:          SeverityHigh,
			Title:             fmt.Sprintf("%d application pods carry disruption-blocking annotations", len(doNotDisruptPods)),
			Detail:            "Hard annotations (`karpenter.sh/do-not-disrupt`, `do-not-evict`, or `safe-to-evict: false`) pin entire nodes and prevent automated compute consolidation or OS/AMI rotation.",
			Recommendation:    "Replace blanket eviction-blocking annotations with scoped PodDisruptionBudgets and graceful `terminationGracePeriodSeconds`.",
			AffectedResources: truncateList(doNotDisruptPods, 8),
		})
	}

	if len(missingPDBWorkloads) > 0 {
		findings = append(findings, Finding{
			ID:                "KARPENTER-02",
			Category:          "Autoscaler Readiness",
			Severity:          SeverityMedium,
			Title:             fmt.Sprintf("%d production multi-replica workloads lack a PodDisruptionBudget", len(missingPDBWorkloads)),
			Detail:            "Without PDBs, node drains during Spot interruption, consolidation, or Kubernetes minor upgrades can evict all replicas simultaneously.",
			Recommendation:    "Add `minAvailable: 50%` or `maxUnavailable: 1` PDBs matching `spec.template.metadata.labels` for all production multi-replica Deployments and StatefulSets.",
			AffectedResources: truncateList(missingPDBWorkloads, 8),
		})
	}

	if len(singleReplicaProd) > 0 {
		wlWord := "workloads run"
		if len(singleReplicaProd) == 1 {
			wlWord = "workload runs"
		}
		findings = append(findings, Finding{
			ID:                "KARPENTER-03",
			Category:          "Resilience & Spot Safety",
			Severity:          SeverityHigh,
			Title:             fmt.Sprintf("%d production %s with only 1 replica", len(singleReplicaProd), wlWord),
			Detail:            "Single-replica Deployments and StatefulSets experience downtime on any Spot reclamation, node failure, or cluster upgrade drain.",
			Recommendation:    "Scale critical workloads to >=2 replicas across availability zones with topologySpreadConstraints, or isolate onto On-Demand node pools.",
			AffectedResources: truncateList(singleReplicaProd, 8),
		})
	}

	if len(missingReqPods) > 0 {
		podWord := "pods run"
		if len(missingReqPods) == 1 {
			podWord = "pod runs"
		}
		findings = append(findings, Finding{
			ID:                "REQUESTS-01",
			Category:          "Scheduling Hygiene",
			Severity:          SeverityHigh,
			Title:             fmt.Sprintf("%d %s without explicit CPU or Memory requests", len(missingReqPods), podWord),
			Detail:            "BestEffort or partially unbounded Burstable pods distort scheduler capacity math, trigger unpredictable OOMKills, and prevent accurate autoscaler node sizing.",
			Recommendation:    "Enforce default LimitRanges per namespace and block unrequested pods in CI/admission using Kyverno or OPA.",
			AffectedResources: truncateList(missingReqPods, 8),
		})
	}

	uniqueHostPinned := uniqueStrings(hostPinnedPods)
	if len(uniqueHostPinned) > 0 {
		podWord := "pods use"
		if len(uniqueHostPinned) == 1 {
			podWord = "pod uses"
		}
		findings = append(findings, Finding{
			ID:                "KARPENTER-04",
			Category:          "Autoscaler Readiness",
			Severity:          SeverityMedium,
			Title:             fmt.Sprintf("%d application %s hostPath volumes or hostPort bindings", len(uniqueHostPinned), podWord),
			Detail:            "Node-local host bindings restrict scheduler placement and complicate automated node replacement or Spot migration.",
			Recommendation:    "Replace hostPath with CSI-backed ephemeral/persistent volumes and route traffic through Services or Gateway API instead of hostPort.",
			AffectedResources: truncateList(uniqueHostPinned, 8),
		})
	}

	if len(unlabeledPods) > 0 {
		findings = append(findings, Finding{
			ID:                "FINOPS-01",
			Category:          "FinOps Attribution",
			Severity:          SeverityLow,
			Title:             fmt.Sprintf("%d application pods lack cost-center or owner labels", len(unlabeledPods)),
			Detail:            "Missing attribution labels prevent mapping Kubernetes spend to product lines or customer cohorts under FinOps FOCUS 1.1.",
			Recommendation:    "Require `cost-center` or `app.kubernetes.io/part-of` labels on all Deployments and StatefulSets via Kyverno ClusterPolicy.",
			AffectedResources: truncateList(unlabeledPods, 8),
		})
	}

	sort.Slice(findings, func(i, j int) bool {
		ri, rj := SeverityRank(findings[i].Severity), SeverityRank(findings[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if findings[i].EstMonthlySavingUSD != findings[j].EstMonthlySavingUSD {
			return findings[i].EstMonthlySavingUSD > findings[j].EstMonthlySavingUSD
		}
		return findings[i].ID < findings[j].ID
	})

	var computeLevers, storageLevers float64
	for _, f := range findings {
		if f.ID == "STORAGE-01" {
			storageLevers += f.EstMonthlySavingUSD
		} else {
			computeLevers += f.EstMonthlySavingUSD
		}
	}
	maxComputeCap := summary.EstMonthlyComputeUSD * 0.62
	cappedCompute := math.Min(computeLevers, maxComputeCap)
	cappedMax := cappedCompute + storageLevers
	conservativeLow := cappedMax * 0.65

	summary.EstMonthlySavingLowUSD = round2(conservativeLow)
	summary.EstMonthlySavingMaxUSD = round2(cappedMax)
	summary.EstAnnualSavingMaxUSD = round2(cappedMax * 12)
	if computeLevers > maxComputeCap && maxComputeCap > 0 {
		summary.SavingsWaterfallNote = fmt.Sprintf(
			"Individual compute levers sum to $%.0f/mo, deduplicated and capped at 62%% of compute run-rate ($%.0f/mo) plus 100%% of orphaned storage ($%.0f/mo) to prevent double-counting.",
			computeLevers, maxComputeCap, storageLevers,
		)
	}

	score := computeScore(findings)
	summary.ReadinessScore = score
	summary.ReadinessGrade = gradeForScore(score)

	return Report{
		SchemaVersion: ReportSchemaVersion,
		ToolVersion:   version,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Pricing:       pricing,
		Summary:       summary,
		Findings:      findings,
	}
}

func computeScore(findings []Finding) int {
	score := 100
	for _, f := range findings {
		switch f.Severity {
		case SeverityCritical:
			score -= 22
		case SeverityHigh:
			score -= 12
		case SeverityMedium:
			score -= 7
		case SeverityLow:
			score -= 3
		}
	}
	if score < 10 {
		return 10
	}
	return score
}

func gradeForScore(score int) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 80:
		return "B"
	case score >= 65:
		return "C"
	case score >= 45:
		return "D"
	default:
		return "F"
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }

func truncateList(items []string, max int) []string {
	if len(items) <= max {
		return items
	}
	out := append([]string{}, items[:max]...)
	out = append(out, fmt.Sprintf("...and %d more", len(items)-max))
	return out
}

func uniqueStrings(items []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range items {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
