package k8s

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	// MaxSnapshotBytes bounds offline snapshot and kubectl JSON reads to prevent OOM DoS.
	MaxSnapshotBytes = 128 << 20 // 128 MiB
)

var validNamespaceRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// CollectOptions configures live read-only cluster collection via kubectl.
type CollectOptions struct {
	Context    string
	Kubeconfig string
	Namespace  string // empty = all namespaces
	Timeout    time.Duration
}

type rawList struct {
	Kind  string            `json:"kind"`
	Items []json.RawMessage `json:"items"`
}

type kindProbe struct {
	Kind string `json:"kind"`
}

// kubectlRunner is replaceable in unit tests.
var kubectlRunner = runKubectlExec

// ValidateNamespace checks that a Kubernetes namespace follows RFC 1123 DNS label syntax.
func ValidateNamespace(ns string) error {
	if ns == "" {
		return nil
	}
	if len(ns) > 63 || !validNamespaceRe.MatchString(ns) {
		return fmt.Errorf("invalid Kubernetes namespace %q", ns)
	}
	return nil
}

// LoadSnapshotFile reads an offline Kubernetes List JSON (from `kubectl get ... -o json`)
// or a pre-assembled ClusterSnapshot JSON file. Zero cluster connectivity required.
func LoadSnapshotFile(path string) (*ClusterSnapshot, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat snapshot %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("snapshot %q is not a regular file", path)
	}
	if info.Size() > MaxSnapshotBytes {
		return nil, fmt.Errorf("snapshot %q exceeds maximum supported size (%d MiB)", path, MaxSnapshotBytes/(1<<20))
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open snapshot %q: %w", path, err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read snapshot %q: %w", path, err)
	}
	if int64(len(data)) > MaxSnapshotBytes {
		return nil, fmt.Errorf("snapshot %q exceeds maximum supported size (%d MiB)", path, MaxSnapshotBytes/(1<<20))
	}

	var probe struct {
		Kind        string `json:"kind"`
		ClusterName string `json:"clusterName"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, fmt.Errorf("parse JSON snapshot %q: %w", path, err)
	}

	if probe.Kind == "" && probe.ClusterName != "" {
		var snap ClusterSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, fmt.Errorf("decode ClusterSnapshot: %w", err)
		}
		snap.Source = "snapshot"
		if snap.PodUsage == nil {
			snap.PodUsage = map[string]UsageMetrics{}
		}
		return &snap, nil
	}

	var list rawList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("decode Kubernetes List JSON: %w", err)
	}

	snap := &ClusterSnapshot{
		ClusterName: filepath.Base(path),
		Source:      "snapshot",
		PodUsage:    map[string]UsageMetrics{},
	}
	if err := ingestRawItems(snap, list.Items); err != nil {
		return nil, err
	}
	return snap, nil
}

// FilterSnapshotByNamespace narrows workloads, PDBs, PVCs, and usage metrics to a single namespace.
func FilterSnapshotByNamespace(snap *ClusterSnapshot, ns string) {
	if snap == nil || ns == "" {
		return
	}
	snap.NamespaceScope = ns

	pods := snap.Pods[:0]
	for _, p := range snap.Pods {
		if p.Metadata.Namespace == ns {
			pods = append(pods, p)
		}
	}
	snap.Pods = pods

	deps := snap.Deployments[:0]
	for _, d := range snap.Deployments {
		if d.Metadata.Namespace == ns {
			deps = append(deps, d)
		}
	}
	snap.Deployments = deps

	sts := snap.StatefulSets[:0]
	for _, s := range snap.StatefulSets {
		if s.Metadata.Namespace == ns {
			sts = append(sts, s)
		}
	}
	snap.StatefulSets = sts

	pdbs := snap.PDBs[:0]
	for _, pdb := range snap.PDBs {
		if pdb.Metadata.Namespace == ns {
			pdbs = append(pdbs, pdb)
		}
	}
	snap.PDBs = pdbs

	pvcs := snap.PVCs[:0]
	for _, pvc := range snap.PVCs {
		if pvc.Metadata.Namespace == ns {
			pvcs = append(pvcs, pvc)
		}
	}
	snap.PVCs = pvcs

	if len(snap.PodUsage) > 0 {
		prefix := ns + "/"
		filtered := make(map[string]UsageMetrics)
		for k, v := range snap.PodUsage {
			if strings.HasPrefix(k, prefix) {
				filtered[k] = v
			}
		}
		snap.PodUsage = filtered
	}
}

// CollectLive runs strictly read-only `kubectl get` commands against the active kubeconfig.
func CollectLive(ctx context.Context, opts CollectOptions) (*ClusterSnapshot, error) {
	if err := ValidateNamespace(opts.Namespace); err != nil {
		return nil, err
	}
	if strings.HasPrefix(opts.Context, "-") {
		return nil, fmt.Errorf("invalid Kubernetes context %q: must not start with '-'", opts.Context)
	}
	if strings.HasPrefix(opts.Kubeconfig, "-") {
		return nil, fmt.Errorf("invalid kubeconfig path %q: must not start with '-'", opts.Kubeconfig)
	}

	kubectlPath := "kubectl"
	if kubectlRunner == nil {
		kubectlRunner = runKubectlExec
	}
	if isDefaultRunner() {
		resolved, err := exec.LookPath("kubectl")
		if err != nil {
			return nil, fmt.Errorf("kubectl binary not found in PATH (use --demo or --snapshot for offline mode): %w", err)
		}
		kubectlPath = resolved
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var baseArgs []string
	if opts.Kubeconfig != "" {
		baseArgs = append(baseArgs, "--kubeconfig="+opts.Kubeconfig)
	}
	if opts.Context != "" {
		baseArgs = append(baseArgs, "--context="+opts.Context)
	}
	buildArgs := func(extra ...string) []string {
		out := make([]string, 0, len(baseArgs)+len(extra))
		out = append(out, baseArgs...)
		out = append(out, extra...)
		return out
	}

	clusterName := opts.Context
	if clusterName == "" {
		if out, err := kubectlRunner(runCtx, kubectlPath, buildArgs("config", "current-context")); err == nil {
			clusterName = strings.TrimSpace(string(out))
		}
	}
	if clusterName == "" {
		clusterName = "current-cluster"
	}

	snap := &ClusterSnapshot{
		ClusterName:    clusterName,
		Source:         "live",
		NamespaceScope: opts.Namespace,
		PodUsage:       map[string]UsageMetrics{},
	}

	nodeBytes, err := kubectlRunner(runCtx, kubectlPath, buildArgs("get", "nodes", "-o", "json"))
	if err != nil {
		return nil, fmt.Errorf("collect nodes: %w", err)
	}
	var nodeList rawList
	if err := json.Unmarshal(nodeBytes, &nodeList); err != nil {
		return nil, fmt.Errorf("decode nodes: %w", err)
	}
	if err := ingestRawItems(snap, nodeList.Items); err != nil {
		return nil, err
	}

	nsArgs := []string{"get", "pods,deployments,statefulsets,pdb,pvc", "-o", "json"}
	if opts.Namespace != "" {
		nsArgs = append(nsArgs, "--namespace="+opts.Namespace)
	} else {
		nsArgs = append(nsArgs, "--all-namespaces")
	}
	resBytes, err := kubectlRunner(runCtx, kubectlPath, buildArgs(nsArgs...))
	if err != nil {
		return nil, fmt.Errorf("collect workloads: %w", err)
	}
	var resList rawList
	if err := json.Unmarshal(resBytes, &resList); err != nil {
		return nil, fmt.Errorf("decode workloads: %w", err)
	}
	if err := ingestRawItems(snap, resList.Items); err != nil {
		return nil, err
	}

	topArgs := []string{"top", "pods", "--no-headers"}
	if opts.Namespace != "" {
		topArgs = append(topArgs, "--namespace="+opts.Namespace)
	} else {
		topArgs = append(topArgs, "--all-namespaces")
	}
	if topOut, err := kubectlRunner(runCtx, kubectlPath, buildArgs(topArgs...)); err == nil {
		parseTopPods(string(topOut), opts.Namespace, snap.PodUsage)
	} else {
		snap.CollectionWarnings = append(snap.CollectionWarnings,
			"Live utilization metrics unavailable (`kubectl top pods` failed; metrics-server may not be installed or RBAC denied). RIGHTSIZE-01 was skipped.")
	}

	return snap, nil
}

func isDefaultRunner() bool {
	return fmt.Sprintf("%p", kubectlRunner) == fmt.Sprintf("%p", runKubectlExec)
}

func runKubectlExec(ctx context.Context, binary string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	out, readErr := io.ReadAll(io.LimitReader(stdoutPipe, MaxSnapshotBytes+1))
	waitErr := cmd.Wait()
	if int64(len(out)) > MaxSnapshotBytes {
		return nil, fmt.Errorf("kubectl output exceeded maximum limit (%d MiB); try scoping with --namespace", MaxSnapshotBytes/(1<<20))
	}
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("%w: %s", waitErr, msg)
		}
		return nil, waitErr
	}
	return out, nil
}

func ingestRawItems(snap *ClusterSnapshot, items []json.RawMessage) error {
	for _, raw := range items {
		var kp kindProbe
		if err := json.Unmarshal(raw, &kp); err != nil {
			continue
		}
		switch kp.Kind {
		case "Node":
			var n Node
			if err := json.Unmarshal(raw, &n); err == nil {
				snap.Nodes = append(snap.Nodes, n)
			}
		case "Pod":
			var p Pod
			if err := json.Unmarshal(raw, &p); err == nil {
				snap.Pods = append(snap.Pods, p)
			}
		case "Deployment":
			var d Deployment
			if err := json.Unmarshal(raw, &d); err == nil {
				snap.Deployments = append(snap.Deployments, d)
			}
		case "StatefulSet":
			var s StatefulSet
			if err := json.Unmarshal(raw, &s); err == nil {
				snap.StatefulSets = append(snap.StatefulSets, s)
			}
		case "PodDisruptionBudget":
			var pdb PodDisruptionBudget
			if err := json.Unmarshal(raw, &pdb); err == nil {
				snap.PDBs = append(snap.PDBs, pdb)
			}
		case "PersistentVolumeClaim":
			var pvc PersistentVolumeClaim
			if err := json.Unmarshal(raw, &pvc); err == nil {
				snap.PVCs = append(snap.PVCs, pvc)
			}
		}
	}
	return nil
}

func parseTopPods(output, singleNamespace string, out map[string]UsageMetrics) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		var ns, name, cpuStr, memStr string
		if singleNamespace != "" && len(fields) >= 3 {
			ns, name, cpuStr, memStr = singleNamespace, fields[0], fields[1], fields[2]
		} else if len(fields) >= 4 {
			ns, name, cpuStr, memStr = fields[0], fields[1], fields[2], fields[3]
		} else {
			continue
		}
		cpu, err1 := ParseCPUCores(cpuStr)
		mem, err2 := ParseBytesGiB(memStr)
		if err1 == nil && err2 == nil {
			out[ns+"/"+name] = UsageMetrics{CPUCores: cpu, MemoryGiB: mem}
		}
	}
}
