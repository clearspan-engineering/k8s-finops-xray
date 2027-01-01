package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/analyzer"
)

// RenderMarkdown outputs a client-ready Executive FinOps & Cluster Readiness Brief.
func RenderMarkdown(w io.Writer, rep analyzer.Report) {
	s := rep.Summary
	fmt.Fprintf(w, "# Kubernetes FinOps X-Ray Report\n\n")
	fmt.Fprintf(w, "- **Cluster:** `%s` (`%s` / `%s`)\n", sanitizeMarkdown(s.ClusterName), s.Source, strings.ToUpper(s.Provider))
	if s.NamespaceScope != "" {
		fmt.Fprintf(w, "- **Namespace Scope:** `%s`\n", sanitizeMarkdown(s.NamespaceScope))
	}
	fmt.Fprintf(w, "- **Generated:** %s\n", rep.GeneratedAt)
	fmt.Fprintf(w, "- **Readiness Grade:** **%s** (%d / 100)\n", s.ReadinessGrade, s.ReadinessScore)
	fmt.Fprintf(w, "- **Tool:** `kubectl-xray` v%s (Clearspan Engineering — https://clearspanengineering.com)\n\n", rep.ToolVersion)

	if len(s.Warnings) > 0 {
		fmt.Fprintf(w, "> **Audit Notices:**\n")
		for _, warn := range s.Warnings {
			fmt.Fprintf(w, "> - %s\n", sanitizeMarkdown(warn))
		}
		fmt.Fprintf(w, "\n")
	}

	fmt.Fprintf(w, "## Executive Summary\n\n")
	fmt.Fprintf(w, "| Metric | Value |\n| :--- | :--- |\n")
	fmt.Fprintf(w, "| Cluster Nodes | %d (%d amd64, %d arm64) |\n", s.NodeCount, s.X86NodeCount, s.ARM64NodeCount)
	fmt.Fprintf(w, "| Workloads & Storage | %d running pods · %d Deployments · %d StatefulSets · %d PVCs |\n",
		s.RunningPodCount, s.DeploymentCount, s.StatefulSetCount, s.PVCCount)
	if s.NamespaceScope == "" {
		fmt.Fprintf(w, "| CPU Requested vs. Allocatable | %.1f%% (%.1f / %.1f vCPU) |\n", s.CPUPackingPct, s.RequestedCPUCores, s.AllocatableCPUCores)
		fmt.Fprintf(w, "| Memory Requested vs. Allocatable | %.1f%% (%.0f / %.0f GiB) |\n", s.MemPackingPct, s.RequestedMemGiB, s.AllocatableMemGiB)
	} else {
		fmt.Fprintf(w, "| Namespace Requested Compute | %.1f vCPU / %.0f GiB RAM |\n", s.RequestedCPUCores, s.RequestedMemGiB)
	}
	if s.HasLiveUsageMetrics {
		fmt.Fprintf(w, "| Live Measured Usage | %.1f vCPU / %.1f GiB |\n", s.UsedCPUCores, s.UsedMemGiB)
	}
	fmt.Fprintf(w, "| Estimated Monthly Run-Rate | %s/mo compute + %s/mo storage |\n",
		formatUSD(s.EstMonthlyComputeUSD), formatUSD(s.EstMonthlyStorageUSD))
	fmt.Fprintf(w, "| **Estimated Recoverable Savings** | **%s – %s/mo (%s/yr upside)** |\n\n",
		formatUSD(s.EstMonthlySavingLowUSD), formatUSD(s.EstMonthlySavingMaxUSD), formatUSD(s.EstAnnualSavingMaxUSD))

	if s.SavingsWaterfallNote != "" {
		fmt.Fprintf(w, "*%s*\n\n", sanitizeMarkdown(s.SavingsWaterfallNote))
	}

	fmt.Fprintf(w, "## Prioritized Findings (%d)\n\n", len(rep.Findings))
	for _, f := range rep.Findings {
		saving := "Operational / Reliability"
		if f.EstMonthlySavingUSD > 0 {
			saving = fmt.Sprintf("~%s/mo", formatUSD(f.EstMonthlySavingUSD))
		}
		fmt.Fprintf(w, "### [%s] %s — %s\n\n", f.Severity, f.ID, sanitizeMarkdown(f.Title))
		fmt.Fprintf(w, "- **Category:** %s | **Estimated Impact:** %s\n", sanitizeMarkdown(f.Category), saving)
		fmt.Fprintf(w, "- **Observation:** %s\n", sanitizeMarkdown(f.Detail))
		fmt.Fprintf(w, "- **Recommended Action:** %s\n", sanitizeMarkdown(f.Recommendation))
		if len(f.AffectedResources) > 0 {
			clean := make([]string, len(f.AffectedResources))
			for i, r := range f.AffectedResources {
				clean[i] = sanitizeMarkdown(r)
			}
			fmt.Fprintf(w, "- **Sample Affected Resources:** `%s`\n", strings.Join(clean, "`, `"))
		}
		fmt.Fprintf(w, "\n")
	}

	fmt.Fprintf(w, "---\n\n*Pricing model uses reference %s on-demand rates ($%.4f/vCPU-hr, $%.4f/GiB-hr, $%.2f/GiB-mo storage). Actual realized savings depend on Enterprise Discount Programs (EDP), Savings Plans, and workload seasonality.*\n",
		strings.ToUpper(rep.Pricing.Provider), rep.Pricing.CPUCoreHourUSD, rep.Pricing.MemGiBHourUSD, rep.Pricing.StorageGiBMo)
}
