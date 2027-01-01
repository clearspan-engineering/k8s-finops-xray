package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIFlagsValidationAndExitCodes(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// --version
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "kubectl-xray") {
		t.Fatalf("unexpected --version result: code=%d out=%q", code, stdout.String())
	}

	// Mutually exclusive flags fail fast
	stderr.Reset()
	if code := run([]string{"--demo", "--snapshot", "foo.json"}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 for mutually exclusive flags, got %d", code)
	}

	// Invalid provider fails fast
	stderr.Reset()
	if code := run([]string{"--demo", "--provider", "azuer"}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 for typo provider, got %d", code)
	}

	// Invalid format fails fast WITHOUT creating output file
	outPath := filepath.Join(t.TempDir(), "should-not-exist.txt")
	stderr.Reset()
	if code := run([]string{"--demo", "--format", "xml", "--output", outPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 for invalid format, got %d", code)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("output file must not be created when flag validation fails")
	}

	// --fail-on high triggers exit code 2 on demo fixture
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--demo", "--format", "json", "--fail-on", "high"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 when --fail-on high matches findings, got %d (stderr=%q)", code, stderr.String())
	}

	// Output file written with 0600 permissions
	mdPath := filepath.Join(t.TempDir(), "report.md")
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--demo", "--format", "markdown", "--output", mdPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0 writing markdown report, got %d (stderr=%q)", code, stderr.String())
	}
	info, err := os.Stat(mdPath)
	if err != nil {
		t.Fatalf("expected output file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600 output permissions, got %o", info.Mode().Perm())
	}
}
