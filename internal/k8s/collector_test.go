package k8s

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadSnapshotFileK8sListAndNative(t *testing.T) {
	dir := t.TempDir()

	listJSON := `{
		"kind": "List",
		"items": [
			{"kind": "Node", "metadata": {"name": "node-1"}, "status": {"allocatable": {"cpu": "4", "memory": "16Gi"}, "nodeInfo": {"architecture": "amd64", "operatingSystem": "linux"}}},
			{"kind": "Pod", "metadata": {"name": "web-1", "namespace": "prod"}, "spec": {"containers": [{"name": "web", "resources": {"requests": {"cpu": "500m", "memory": "1Gi"}}}]}, "status": {"phase": "Running"}},
			{"kind": "StatefulSet", "metadata": {"name": "pg", "namespace": "prod"}, "spec": {"replicas": 2}}
		]
	}`
	listPath := filepath.Join(dir, "acme-prod.json")
	if err := os.WriteFile(listPath, []byte(listJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	snap, err := LoadSnapshotFile(listPath)
	if err != nil {
		t.Fatalf("LoadSnapshotFile list err: %v", err)
	}
	if snap.ClusterName != "acme-prod.json" {
		t.Errorf("expected ClusterName to be basename only, got %q", snap.ClusterName)
	}
	if len(snap.Nodes) != 1 || len(snap.Pods) != 1 || len(snap.StatefulSets) != 1 {
		t.Fatalf("unexpected counts: nodes=%d pods=%d sts=%d", len(snap.Nodes), len(snap.Pods), len(snap.StatefulSets))
	}

	nativePath := filepath.Join(dir, "native.json")
	if err := os.WriteFile(nativePath, []byte(`{"clusterName":"eks-east","nodes":[{"metadata":{"name":"n1"}}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	nativeSnap, err := LoadSnapshotFile(nativePath)
	if err != nil {
		t.Fatalf("LoadSnapshotFile native err: %v", err)
	}
	if nativeSnap.ClusterName != "eks-east" || len(nativeSnap.Nodes) != 1 {
		t.Fatalf("unexpected native snap: %+v", nativeSnap)
	}
}

func TestParseTopPods(t *testing.T) {
	out := map[string]UsageMetrics{}
	parseTopPods("prod web-1 120m 256Mi\nprod bad-1 <unknown> 100Mi\n", "", out)
	if len(out) != 1 {
		t.Fatalf("expected 1 valid usage entry, got %d", len(out))
	}
	if out["prod/web-1"].CPUCores != 0.12 {
		t.Errorf("expected 0.12 CPU, got %v", out["prod/web-1"].CPUCores)
	}

	single := map[string]UsageMetrics{}
	parseTopPods("api-1 500m 1Gi\n", "payments", single)
	if single["payments/api-1"].MemoryGiB != 1.0 {
		t.Errorf("expected 1Gi in single-ns mode, got %+v", single)
	}
}

func TestCollectLiveMockedWithMetricsFallback(t *testing.T) {
	orig := kubectlRunner
	t.Cleanup(func() { kubectlRunner = orig })

	kubectlRunner = func(ctx context.Context, binary string, args []string) ([]byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.Contains(joined, "current-context"):
			return []byte("prod-eks-us-east-1\n"), nil
		case strings.Contains(joined, "get nodes"):
			return []byte(`{"kind":"List","items":[{"kind":"Node","metadata":{"name":"n1"},"status":{"allocatable":{"cpu":"8","memory":"32Gi"},"nodeInfo":{"architecture":"arm64","operatingSystem":"linux"}}}]}`), nil
		case strings.Contains(joined, "get pods,deployments"):
			return []byte(`{"kind":"List","items":[{"kind":"Pod","metadata":{"name":"p1","namespace":"payments"},"spec":{"containers":[{"name":"app","resources":{"requests":{"cpu":"1","memory":"2Gi"}}}]},"status":{"phase":"Running"}}]}`), nil
		case strings.Contains(joined, "top pods"):
			return nil, errors.New("metrics API not available")
		default:
			return nil, errors.New("unexpected args: " + joined)
		}
	}

	snap, err := CollectLive(context.Background(), CollectOptions{Namespace: "payments", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("CollectLive error: %v", err)
	}
	if snap.ClusterName != "prod-eks-us-east-1" || snap.NamespaceScope != "payments" {
		t.Fatalf("unexpected snap metadata: %+v", snap)
	}
	if len(snap.CollectionWarnings) == 0 {
		t.Fatalf("expected warning when kubectl top pods fails")
	}

	if _, err := CollectLive(context.Background(), CollectOptions{Context: "--insecure"}); err == nil {
		t.Fatalf("expected error on context starting with '-'")
	}
	if err := ValidateNamespace("BAD_NS"); err == nil {
		t.Fatalf("expected error on invalid namespace")
	}
}
