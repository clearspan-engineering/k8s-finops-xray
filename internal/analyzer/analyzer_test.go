package analyzer

import (
	"strings"
	"testing"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/k8s"
)

func TestAnalyzeDemoClusterDetectsCoreFindings(t *testing.T) {
	snap := k8s.DemoClusterSnapshot()
	report := Analyze(snap, PricingForProvider("aws"), "0.2.0-test")

	if report.SchemaVersion != ReportSchemaVersion {
		t.Fatalf("expected schemaVersion %q, got %q", ReportSchemaVersion, report.SchemaVersion)
	}
	if report.Summary.NodeCount != 16 {
		t.Fatalf("expected 16 nodes, got %d", report.Summary.NodeCount)
	}
	if report.Summary.EstMonthlySavingMaxUSD <= 0 {
		t.Fatalf("expected positive monthly savings estimate, got %v", report.Summary.EstMonthlySavingMaxUSD)
	}
	if report.Summary.EstMonthlySavingLowUSD >= report.Summary.EstMonthlySavingMaxUSD {
		t.Fatalf("expected low savings < max savings: %v vs %v",
			report.Summary.EstMonthlySavingLowUSD, report.Summary.EstMonthlySavingMaxUSD)
	}
	if report.Summary.SavingsWaterfallNote == "" {
		t.Errorf("expected deduplication waterfall note when compute levers exceed 62%% cap")
	}

	expectedIDs := map[string]bool{
		"PACKING-01":   false,
		"RIGHTSIZE-01": false,
		"ARCH-01":      false,
		"NONPROD-01":   false,
		"STORAGE-01":   false,
		"KARPENTER-01": false,
		"KARPENTER-02": false,
		"KARPENTER-03": false,
		"REQUESTS-01":  false,
		"FINOPS-01":    false,
	}

	for _, f := range report.Findings {
		if _, tracked := expectedIDs[f.ID]; tracked {
			expectedIDs[f.ID] = true
		}
	}

	for id, found := range expectedIDs {
		if !found {
			t.Errorf("expected finding %s in demo cluster audit, but it was missing", id)
		}
	}
}

func TestAnalyzeWellPackedARM64ClusterGetsHighGrade(t *testing.T) {
	rep := int32(2)
	snap := &k8s.ClusterSnapshot{
		ClusterName: "clean-cluster",
		Source:      "test",
		Nodes: []k8s.Node{
			{
				Metadata: k8s.ObjectMeta{Name: "arm-1", Labels: map[string]string{"kubernetes.io/arch": "arm64"}},
				Status: k8s.NodeStatus{
					Allocatable: map[string]string{"cpu": "4", "memory": "8Gi"},
					NodeInfo:    k8s.NodeSystemInfo{Architecture: "arm64", OperatingSystem: "linux"},
				},
			},
		},
		Deployments: []k8s.Deployment{
			{
				Metadata: k8s.ObjectMeta{Name: "api", Namespace: "prod"},
				Spec: k8s.DeploymentSpec{
					Replicas: &rep,
					Selector: &k8s.LabelSelector{MatchLabels: map[string]string{"app": "api"}},
					Template: k8s.PodTemplateSpec{Metadata: k8s.ObjectMeta{Labels: map[string]string{"app": "api"}}},
				},
			},
		},
		PDBs: []k8s.PodDisruptionBudget{
			{
				Metadata: k8s.ObjectMeta{Name: "api-pdb", Namespace: "prod"},
				Spec:     k8s.PodDisruptionBudgetSpec{Selector: &k8s.LabelSelector{MatchLabels: map[string]string{"app": "api"}}},
			},
		},
		Pods: []k8s.Pod{
			{
				Metadata: k8s.ObjectMeta{
					Name:      "api-1",
					Namespace: "prod",
					Labels:    map[string]string{"app": "api", "cost-center": "cc-core"},
				},
				Spec: k8s.PodSpec{
					Containers: []k8s.Container{{
						Name: "api",
						Resources: k8s.ResourceRequirements{
							Requests: map[string]string{"cpu": "1500m", "memory": "3Gi"},
						},
					}},
				},
				Status: k8s.PodStatus{Phase: "Running"},
			},
			{
				Metadata: k8s.ObjectMeta{
					Name:      "api-2",
					Namespace: "prod",
					Labels:    map[string]string{"app": "api", "cost-center": "cc-core"},
				},
				Spec: k8s.PodSpec{
					Containers: []k8s.Container{{
						Name: "api",
						Resources: k8s.ResourceRequirements{
							Requests: map[string]string{"cpu": "1500m", "memory": "3Gi"},
						},
					}},
				},
				Status: k8s.PodStatus{Phase: "Running"},
			},
		},
	}

	report := Analyze(snap, PricingForProvider("aws"), "0.2.0-test")
	if report.Summary.ReadinessGrade != "A" {
		t.Errorf("expected grade A for clean ARM64 cluster, got %s (score=%d, findings=%d)",
			report.Summary.ReadinessGrade, report.Summary.ReadinessScore, len(report.Findings))
	}
}

func TestEdgeCasesHardening(t *testing.T) {
	if isNonProdNamespace("backstage") || isNonProdNamespace("device-gateway") || isNonProdNamespace("attestation") {
		t.Fatalf("prod namespaces misclassified as non-prod")
	}
	if !isNonProdNamespace("staging") || !isNonProdNamespace("payments-dev") || !isNonProdNamespace("qa-us-east") {
		t.Fatalf("real non-prod namespaces were missed")
	}

	demo := k8s.DemoClusterSnapshot()
	k8s.FilterSnapshotByNamespace(demo, "payments")
	nsRep := Analyze(demo, PricingForProvider("gcp"), "0.2.0-test")
	for _, f := range nsRep.Findings {
		if f.ID == "PACKING-01" || f.ID == "ARCH-01" {
			t.Errorf("namespace-scoped scan should not emit %s", f.ID)
		}
	}

	two := int32(2)
	one := int32(1)
	snap := &k8s.ClusterSnapshot{
		ClusterName: "edge-case-cluster",
		Source:      "test",
		Nodes: []k8s.Node{
			{
				Metadata: k8s.ObjectMeta{Name: "win-1"},
				Status: k8s.NodeStatus{
					Allocatable: map[string]string{"cpu": "8", "memory": "16Gi"},
					NodeInfo:    k8s.NodeSystemInfo{Architecture: "amd64", OperatingSystem: "windows"},
				},
			},
			{
				Metadata: k8s.ObjectMeta{Name: "gpu-1"},
				Status: k8s.NodeStatus{
					Allocatable: map[string]string{"cpu": "8", "memory": "32Gi", "nvidia.com/gpu": "1"},
					NodeInfo:    k8s.NodeSystemInfo{Architecture: "amd64", OperatingSystem: "linux"},
				},
			},
		},
		StatefulSets: []k8s.StatefulSet{
			{Metadata: k8s.ObjectMeta{Name: "redis", Namespace: "prod"}, Spec: k8s.StatefulSetSpec{Replicas: &two}},
			{Metadata: k8s.ObjectMeta{Name: "solo-db", Namespace: "prod"}, Spec: k8s.StatefulSetSpec{Replicas: &one}},
		},
		PVCs: []k8s.PersistentVolumeClaim{
			{
				Metadata: k8s.ObjectMeta{Name: "pending-pvc", Namespace: "prod"},
				Spec:     k8s.PVCSpec{Resources: k8s.ResourceRequirements{Requests: map[string]string{"storage": "500Gi"}}},
				Status:   k8s.PVCStatus{Phase: "Pending"},
			},
		},
		Pods: []k8s.Pod{
			{
				Metadata: k8s.ObjectMeta{Name: "pinned-pod", Namespace: "prod", Labels: map[string]string{"cost-center": "c1"}},
				Spec: k8s.PodSpec{
					Volumes: []k8s.Volume{
						{Name: "v1", HostPath: &k8s.HostPathVolumeSource{Path: "/var/a"}},
						{Name: "v2", HostPath: &k8s.HostPathVolumeSource{Path: "/var/b"}},
					},
					Containers: []k8s.Container{{
						Name:      "app",
						Ports:     []k8s.ContainerPort{{ContainerPort: 8080, HostPort: 8080}},
						Resources: k8s.ResourceRequirements{Requests: map[string]string{"cpu": "1", "memory": "1Gi"}},
					}},
				},
				Status: k8s.PodStatus{Phase: "Running"},
			},
			{
				Metadata: k8s.ObjectMeta{
					Name:            "node-agent",
					Namespace:       "prod",
					OwnerReferences: []k8s.OwnerReference{{Kind: "DaemonSet", Name: "node-agent"}},
				},
				Spec: k8s.PodSpec{
					Volumes:    []k8s.Volume{{Name: "host", HostPath: &k8s.HostPathVolumeSource{Path: "/proc"}}},
					Containers: []k8s.Container{{Name: "agent"}},
				},
				Status: k8s.PodStatus{Phase: "Running"},
			},
		},
	}

	edgeRep := Analyze(snap, PricingForProvider("azure"), "0.2.0-test")
	var foundHostPinned, foundStsPDB, foundStsSingle bool
	for _, f := range edgeRep.Findings {
		switch f.ID {
		case "ARCH-01":
			t.Errorf("Windows and GPU x86 nodes should not trigger ARCH-01")
		case "STORAGE-01":
			t.Errorf("Pending PVC should not trigger STORAGE-01")
		case "KARPENTER-04":
			foundHostPinned = true
			if !strings.HasPrefix(f.Title, "1 application pod uses") {
				t.Errorf("expected deduplicated count of 1 pod in KARPENTER-04 title, got %q", f.Title)
			}
		case "KARPENTER-02":
			foundStsPDB = true
		case "KARPENTER-03":
			foundStsSingle = true
		case "REQUESTS-01":
			t.Errorf("DaemonSet pod should not trigger REQUESTS-01")
		}
	}
	if !foundHostPinned || !foundStsPDB || !foundStsSingle {
		t.Fatalf("expected KARPENTER-04 (%v), KARPENTER-02 (%v), KARPENTER-03 (%v)", foundHostPinned, foundStsPDB, foundStsSingle)
	}
}

func TestValidateProvider(t *testing.T) {
	if _, err := ValidateProvider("aws"); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateProvider("gke"); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateProvider("aks"); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateProvider("azuer"); err == nil {
		t.Fatalf("expected error on typo provider 'azuer'")
	}
}
