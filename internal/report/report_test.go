package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/analyzer"
	"github.com/clearspan-engineering/k8s-finops-xray/internal/k8s"
)

func TestRenderAllFormatsAndSanitization(t *testing.T) {
	snap := k8s.DemoClusterSnapshot()
	snap.ClusterName = "prod\x1b[31m-evil`cluster\n"
	rep := analyzer.Analyze(snap, analyzer.PricingForProvider("aws"), "0.2.0-test")

	var term bytes.Buffer
	RenderTerminal(&term, rep, true)
	termOut := term.String()
	if strings.Contains(termOut, "\x1b[") {
		t.Errorf("terminal output with noColor=true must strip ANSI escapes from untrusted cluster names")
	}
	if !strings.Contains(termOut, "kubectl-xray --format markdown") {
		t.Errorf("expected footer to reference kubectl-xray binary")
	}

	var md bytes.Buffer
	RenderMarkdown(&md, rep)
	mdOut := md.String()
	if strings.Contains(mdOut, "evil`cluster") {
		t.Errorf("markdown output must sanitize backticks in untrusted cluster names")
	}

	var js bytes.Buffer
	if err := RenderJSON(&js, rep); err != nil {
		t.Fatalf("RenderJSON error: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(js.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if parsed["schemaVersion"] != analyzer.ReportSchemaVersion {
		t.Errorf("expected schemaVersion %q, got %v", analyzer.ReportSchemaVersion, parsed["schemaVersion"])
	}

	var sarif bytes.Buffer
	if err := RenderSARIF(&sarif, rep); err != nil {
		t.Fatalf("RenderSARIF error: %v", err)
	}
	if !strings.Contains(sarif.String(), `"version": "2.1.0"`) {
		t.Errorf("expected SARIF 2.1.0 output")
	}
}

func TestFormatUSD(t *testing.T) {
	if got := formatUSD(0); got != "$0" {
		t.Errorf("got %q", got)
	}
	if got := formatUSD(-500); got != "-$500" {
		t.Errorf("got %q", got)
	}
	if got := formatUSD(12345.6); got != "$12,346" {
		t.Errorf("got %q", got)
	}
}
