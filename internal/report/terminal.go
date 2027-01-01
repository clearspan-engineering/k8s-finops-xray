package report

import (
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/analyzer"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiRed    = "\033[31m"
	ansiCyan   = "\033[36m"
)

// RenderTerminal writes a crisp, ANSI-styled executive summary to w.
func RenderTerminal(w io.Writer, rep analyzer.Report, noColor bool) {
	c := func(code, text string) string {
		if noColor {
			return text
		}
		return code + text + ansiReset
	}

	s := rep.Summary
	fmt.Fprintf(w, "\n%s\n", c(ansiBold+ansiCyan, "CLEARSPAN K8S FINOPS X-RAY  v"+rep.ToolVersion))
	fmt.Fprintf(w, "%s\n\n", c(ansiDim, strings.Repeat("─", 74)))

	scopeLabel := ""
	if s.NamespaceScope != "" {
		scopeLabel = " · ns=" + sanitizeTerminal(s.NamespaceScope)
	}
	fmt.Fprintf(w, "  Cluster:          %s (%s / %s%s)\n", c(ansiBold, sanitizeTerminal(s.ClusterName)), s.Source, strings.ToUpper(s.Provider), scopeLabel)
	fmt.Fprintf(w, "  Inventory:        %d nodes (%d amd64, %d arm64) · %d running pods · %d deploy · %d sts · %d PVCs\n",
		s.NodeCount, s.X86NodeCount, s.ARM64NodeCount, s.RunningPodCount, s.DeploymentCount, s.StatefulSetCount, s.PVCCount)
	if s.NamespaceScope == "" {
		fmt.Fprintf(w, "  Requested Pack:   %.1f%% CPU (%.1f / %.1f vCPU) · %.1f%% Mem (%.0f / %.0f GiB)\n",
			s.CPUPackingPct, s.RequestedCPUCores, s.AllocatableCPUCores,
			s.MemPackingPct, s.RequestedMemGiB, s.AllocatableMemGiB)
	} else {
		fmt.Fprintf(w, "  Namespace Req:    %.1f vCPU · %.0f GiB RAM requested\n", s.RequestedCPUCores, s.RequestedMemGiB)
	}
	if s.HasLiveUsageMetrics {
		fmt.Fprintf(w, "  Live Usage:       %.1f vCPU · %.1f GiB (from metrics-server)\n", s.UsedCPUCores, s.UsedMemGiB)
	}

	gradeColor := ansiGreen
	if s.ReadinessGrade == "C" {
		gradeColor = ansiYellow
	} else if s.ReadinessGrade == "D" || s.ReadinessGrade == "F" {
		gradeColor = ansiRed
	}
	fmt.Fprintf(w, "  Readiness Grade:  %s (%d / 100)\n", c(ansiBold+gradeColor, s.ReadinessGrade), s.ReadinessScore)
	fmt.Fprintf(w, "  Est. Run-Rate:    %s/mo compute + %s/mo storage\n",
		formatUSD(s.EstMonthlyComputeUSD), formatUSD(s.EstMonthlyStorageUSD))
	fmt.Fprintf(w, "  Est. Savings:     %s – %s/mo  (%s/yr upside)\n",
		c(ansiBold+ansiGreen, formatUSD(s.EstMonthlySavingLowUSD)),
		c(ansiBold+ansiGreen, formatUSD(s.EstMonthlySavingMaxUSD)),
		c(ansiBold+ansiGreen, formatUSD(s.EstAnnualSavingMaxUSD)),
	)
	if s.SavingsWaterfallNote != "" {
		fmt.Fprintf(w, "  %s %s\n", c(ansiDim, "Note:"), c(ansiDim, sanitizeTerminal(s.SavingsWaterfallNote)))
	}
	for _, warn := range s.Warnings {
		fmt.Fprintf(w, "  %s %s\n", c(ansiYellow, "Warn:"), sanitizeTerminal(warn))
	}
	fmt.Fprintln(w)

	fmt.Fprintf(w, "%s\n", c(ansiBold, fmt.Sprintf("FINDINGS (%d)", len(rep.Findings))))
	fmt.Fprintf(w, "%s\n", c(ansiDim, strings.Repeat("─", 74)))

	if len(rep.Findings) == 0 {
		fmt.Fprintf(w, "  %s No major FinOps or autoscaler readiness blockers detected.\n\n", c(ansiGreen, "✓"))
		return
	}

	for _, f := range rep.Findings {
		sevColor := ansiCyan
		switch f.Severity {
		case analyzer.SeverityCritical:
			sevColor = ansiBold + ansiRed
		case analyzer.SeverityHigh:
			sevColor = ansiRed
		case analyzer.SeverityMedium:
			sevColor = ansiYellow
		}

		savingTag := ""
		if f.EstMonthlySavingUSD > 0 {
			savingTag = c(ansiGreen, fmt.Sprintf("  [~%s/mo]", formatUSD(f.EstMonthlySavingUSD)))
		}

		fmt.Fprintf(w, "\n  [%s] %s — %s%s\n",
			c(sevColor, fmt.Sprintf("%-8s", string(f.Severity))),
			c(ansiDim, f.ID),
			c(ansiBold, sanitizeTerminal(f.Title)),
			savingTag,
		)
		fmt.Fprintf(w, "    %s\n", sanitizeTerminal(f.Detail))
		fmt.Fprintf(w, "    %s %s\n", c(ansiCyan, "Fix:"), sanitizeTerminal(f.Recommendation))
		if len(f.AffectedResources) > 0 {
			cleanRes := make([]string, len(f.AffectedResources))
			for i, r := range f.AffectedResources {
				cleanRes[i] = sanitizeTerminal(r)
			}
			fmt.Fprintf(w, "    %s %s\n", c(ansiDim, "Affected:"), strings.Join(cleanRes, ", "))
		}
	}

	fmt.Fprintf(w, "\n%s\n", c(ansiDim, strings.Repeat("─", 74)))
	fmt.Fprintf(w, "%s\n\n", c(ansiDim, "Export an executive Markdown brief: kubectl-xray --format markdown --output xray-report.md"))
}

func formatUSD(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "$0"
	}
	neg := v < 0
	abs := math.Abs(v)
	rounded := int64(math.Round(abs))
	s := fmt.Sprintf("%d", rounded)
	var out []byte
	if len(s) <= 3 {
		out = []byte(s)
	} else {
		rem := len(s) % 3
		if rem > 0 {
			out = append(out, s[:rem]...)
			if len(s) > rem {
				out = append(out, ',')
			}
		}
		for i := rem; i < len(s); i += 3 {
			if i > rem {
				out = append(out, ',')
			}
			out = append(out, s[i:i+3]...)
		}
	}
	if neg && rounded > 0 {
		return "-$" + string(out)
	}
	return "$" + string(out)
}
