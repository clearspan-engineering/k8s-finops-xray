package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/analyzer"
	"github.com/clearspan-engineering/k8s-finops-xray/internal/k8s"
	"github.com/clearspan-engineering/k8s-finops-xray/internal/report"
)

// version can be overridden at build time via -ldflags "-X main.version=0.2.0".
var version = "0.2.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("kubectl-xray", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		demoMode     bool
		snapshotPath string
		kubeContext  string
		kubeconfig   string
		namespace    string
		provider     string
		format       string
		outputPath   string
		failOn       string
		minScore     int
		noColor      bool
		showVersion  bool
		timeoutSec   int
	)

	fs.Usage = func() {
		fmt.Fprintf(stderr, `kubectl-xray v%s — Read-only Kubernetes FinOps & Cluster Rightsizing Auditor

Usage:
  kubectl-xray [flags]

Examples:
  kubectl-xray --demo
  kubectl-xray --provider aws --format markdown --output xray-report.md
  kubectl-xray --snapshot cluster-snapshot.json --provider gcp --format sarif
  kubectl-xray -n payments --fail-on high --min-score 75

Exit Codes:
  0  Audit completed within thresholds
  1  Invalid flags, collection failure, or I/O error
  2  Policy gate failed (--fail-on severity matched or score below --min-score)

Flags:
`, version)
		fs.PrintDefaults()
	}

	fs.BoolVar(&demoMode, "demo", false, "Run against a built-in realistic 16-node enterprise cluster fixture")
	fs.StringVar(&snapshotPath, "snapshot", "", "Analyze an offline JSON file from 'kubectl get nodes,pods,deployments,statefulsets,pdb,pvc -A -o json'")
	fs.StringVar(&kubeContext, "context", "", "Kubernetes context to inspect (defaults to current-context)")
	fs.StringVar(&kubeconfig, "kubeconfig", "", "Path to kubeconfig file")
	fs.StringVar(&namespace, "namespace", "", "Restrict workload analysis to a single namespace (default: all namespaces)")
	fs.StringVar(&namespace, "n", "", "Shorthand for --namespace")
	fs.StringVar(&provider, "provider", "aws", "Reference cloud pricing profile: aws | gcp | azure")
	fs.StringVar(&format, "format", "terminal", "Output format: terminal | markdown | json | sarif")
	fs.StringVar(&outputPath, "output", "", "Optional file path to write report instead of stdout (mode 0600)")
	fs.StringVar(&failOn, "fail-on", "", "Exit with code 2 if any finding meets/exceeds severity: critical | high | medium | low")
	fs.IntVar(&minScore, "min-score", 0, "Exit with code 2 if ReadinessScore is strictly below this threshold (0 = disabled)")
	fs.BoolVar(&noColor, "no-color", false, "Disable ANSI color codes in terminal output (also honors NO_COLOR and non-TTY stdout)")
	fs.IntVar(&timeoutSec, "timeout", 30, "Timeout in seconds for live kubectl collection")
	fs.BoolVar(&showVersion, "version", false, "Print version and exit")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}

	if showVersion {
		fmt.Fprintf(stdout, "kubectl-xray v%s\n", version)
		return 0
	}

	// Fail-fast flag validation before running any cluster calls or creating output files
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "error: unexpected positional arguments: %v\n", fs.Args())
		return 1
	}
	if demoMode && snapshotPath != "" {
		fmt.Fprintf(stderr, "error: --demo and --snapshot are mutually exclusive\n")
		return 1
	}
	if timeoutSec <= 0 {
		fmt.Fprintf(stderr, "error: --timeout must be greater than 0 (got %d)\n", timeoutSec)
		return 1
	}
	if minScore < 0 || minScore > 100 {
		fmt.Fprintf(stderr, "error: --min-score must be between 0 and 100 (got %d)\n", minScore)
		return 1
	}
	if err := k8s.ValidateNamespace(namespace); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	pricing, err := analyzer.ValidateProvider(provider)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	normFormat := strings.ToLower(strings.TrimSpace(format))
	switch normFormat {
	case "terminal", "text", "markdown", "md", "json", "sarif":
	default:
		fmt.Fprintf(stderr, "error: unsupported format %q (expected terminal, markdown, json, or sarif)\n", format)
		return 1
	}

	var failSev analyzer.Severity
	if failOn != "" {
		failSev, err = analyzer.ParseSeverity(failOn)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	}

	var snap *k8s.ClusterSnapshot
	switch {
	case demoMode:
		snap = k8s.DemoClusterSnapshot()
		if namespace != "" {
			k8s.FilterSnapshotByNamespace(snap, namespace)
		}
	case snapshotPath != "":
		snap, err = k8s.LoadSnapshotFile(snapshotPath)
		if err == nil && namespace != "" {
			k8s.FilterSnapshotByNamespace(snap, namespace)
		}
	default:
		snap, err = k8s.CollectLive(context.Background(), k8s.CollectOptions{
			Context:    kubeContext,
			Kubeconfig: kubeconfig,
			Namespace:  namespace,
			Timeout:    time.Duration(timeoutSec) * time.Second,
		})
	}

	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		fmt.Fprintf(stderr, "hint: run with --demo to preview the engine without a live cluster, or --snapshot <file.json> for air-gapped audits.\n")
		return 1
	}

	rep := analyzer.Analyze(snap, pricing, version)

	effectiveNoColor := noColor || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
	var out io.Writer = stdout
	var outFile *os.File
	if outputPath != "" {
		outFile, err = os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			fmt.Fprintf(stderr, "error creating output file %q: %v\n", outputPath, err)
			return 1
		}
		out = outFile
		effectiveNoColor = true
	} else if f, ok := stdout.(*os.File); ok {
		if info, statErr := f.Stat(); statErr == nil && (info.Mode()&os.ModeCharDevice) == 0 {
			effectiveNoColor = true
		}
	}

	var renderErr error
	switch normFormat {
	case "terminal", "text":
		report.RenderTerminal(out, rep, effectiveNoColor)
	case "markdown", "md":
		report.RenderMarkdown(out, rep)
	case "json":
		renderErr = report.RenderJSON(out, rep)
	case "sarif":
		renderErr = report.RenderSARIF(out, rep)
	}

	if outFile != nil {
		closeErr := outFile.Close()
		if renderErr == nil && closeErr != nil {
			renderErr = closeErr
		}
	}
	if renderErr != nil {
		fmt.Fprintf(stderr, "error writing %s report: %v\n", normFormat, renderErr)
		return 1
	}

	if outputPath != "" {
		fmt.Fprintf(stderr, "Wrote %s report to %s\n", normFormat, outputPath)
	}

	if failSev != "" {
		thresholdRank := analyzer.SeverityRank(failSev)
		for _, f := range rep.Findings {
			if analyzer.SeverityRank(f.Severity) <= thresholdRank {
				return 2
			}
		}
	}
	if minScore > 0 && rep.Summary.ReadinessScore < minScore {
		return 2
	}

	return 0
}
