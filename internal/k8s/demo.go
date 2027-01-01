package k8s

import "fmt"

func int32Ptr(v int32) *int32 { return &v }
func strPtr(v string) *string { return &v }

// DemoClusterSnapshot builds a realistic 16-node multi-namespace enterprise cluster fixture
// demonstrating typical Kubernetes FinOps waste and Karpenter consolidation blockers.
func DemoClusterSnapshot() *ClusterSnapshot {
	snap := &ClusterSnapshot{
		ClusterName: "eks-prod-us-east-1 (demo)",
		Source:      "demo",
		PodUsage:    map[string]UsageMetrics{},
	}

	// 14 static On-Demand x86_64 nodes (m6i.4xlarge: 16 vCPU, 64 GiB) + 2 Graviton arm64 nodes
	for i := 1; i <= 14; i++ {
		snap.Nodes = append(snap.Nodes, Node{
			Metadata: ObjectMeta{
				Name: fmt.Sprintf("ip-10-0-1-%d.ec2.internal", 10+i),
				Labels: map[string]string{
					"kubernetes.io/arch":            "amd64",
					"node.kubernetes.io/instance-type": "m6i.4xlarge",
					"eks.amazonaws.com/capacityType": "ON_DEMAND",
				},
			},
			Status: NodeStatus{
				Allocatable: map[string]string{"cpu": "15800m", "memory": "60Gi"},
				Capacity:    map[string]string{"cpu": "16", "memory": "64Gi"},
				NodeInfo:    NodeSystemInfo{Architecture: "amd64", KubeletVersion: "v1.31.4", OperatingSystem: "linux"},
			},
		})
	}
	for i := 1; i <= 2; i++ {
		snap.Nodes = append(snap.Nodes, Node{
			Metadata: ObjectMeta{
				Name: fmt.Sprintf("ip-10-0-2-%d.ec2.internal", 20+i),
				Labels: map[string]string{
					"kubernetes.io/arch":             "arm64",
					"node.kubernetes.io/instance-type": "m7g.4xlarge",
					"karpenter.sh/capacity-type":     "spot",
				},
			},
			Status: NodeStatus{
				Allocatable: map[string]string{"cpu": "15800m", "memory": "60Gi"},
				Capacity:    map[string]string{"cpu": "16", "memory": "64Gi"},
				NodeInfo:    NodeSystemInfo{Architecture: "arm64", KubeletVersion: "v1.31.4", OperatingSystem: "linux"},
			},
		})
	}

	// Production Deployments
	snap.Deployments = []Deployment{
		{
			Metadata: ObjectMeta{
				Name:      "payments-api",
				Namespace: "prod-payments",
				Labels:    map[string]string{"app": "payments-api", "cost-center": "cc-payments"},
			},
			Spec: DeploymentSpec{
				Replicas: int32Ptr(6),
				Selector: &LabelSelector{MatchLabels: map[string]string{"app": "payments-api"}},
			},
		},
		{
			Metadata: ObjectMeta{
				Name:      "ledger-worker",
				Namespace: "prod-payments",
				Labels:    map[string]string{"app": "ledger-worker"}, // missing cost-center
			},
			Spec: DeploymentSpec{
				Replicas: int32Ptr(4), // missing PDB!
				Selector: &LabelSelector{MatchLabels: map[string]string{"app": "ledger-worker"}},
			},
		},
		{
			Metadata: ObjectMeta{
				Name:      "ai-router",
				Namespace: "prod-ai",
				Labels:    map[string]string{"app": "ai-router"}, // missing cost-center & PDB
			},
			Spec: DeploymentSpec{
				Replicas: int32Ptr(1), // single-replica prod deployment (Spot risk)
				Selector: &LabelSelector{MatchLabels: map[string]string{"app": "ai-router"}},
			},
		},
		{
			Metadata: ObjectMeta{
				Name:      "checkout-web",
				Namespace: "staging",
				Labels:    map[string]string{"app": "checkout-web"},
			},
			Spec: DeploymentSpec{
				Replicas: int32Ptr(4), // non-prod running 4 replicas 24/7
				Selector: &LabelSelector{MatchLabels: map[string]string{"app": "checkout-web"}},
			},
		},
		{
			Metadata: ObjectMeta{
				Name:      "search-indexer",
				Namespace: "dev-sandbox",
				Labels:    map[string]string{"app": "search-indexer"},
			},
			Spec: DeploymentSpec{
				Replicas: int32Ptr(3), // non-prod running 24/7
				Selector: &LabelSelector{MatchLabels: map[string]string{"app": "search-indexer"}},
			},
		},
	}

	// Only payments-api has a PDB (ledger-worker does not)
	snap.PDBs = []PodDisruptionBudget{
		{
			Metadata: ObjectMeta{Name: "payments-api-pdb", Namespace: "prod-payments"},
			Spec:     PodDisruptionBudgetSpec{Selector: &LabelSelector{MatchLabels: map[string]string{"app": "payments-api"}}},
		},
	}

	// Running Pods with realistic over-provisioning, Karpenter blockers, and missing requests
	for i := 1; i <= 6; i++ {
		name := fmt.Sprintf("payments-api-%d", i)
		snap.Pods = append(snap.Pods, Pod{
			Metadata: ObjectMeta{
				Name:      name,
				Namespace: "prod-payments",
				Labels:    map[string]string{"app": "payments-api", "cost-center": "cc-payments"},
			},
			Spec: PodSpec{
				NodeName: fmt.Sprintf("ip-10-0-1-%d.ec2.internal", 10+i),
				Containers: []Container{{
					Name:  "api",
					Image: "ghcr.io/company/payments-api:v4.2.1",
					Resources: ResourceRequirements{
						Requests: map[string]string{"cpu": "2000m", "memory": "4Gi"},
						Limits:   map[string]string{"cpu": "4000m", "memory": "8Gi"},
					},
				}},
			},
			Status: PodStatus{Phase: "Running"},
		})
		// Actually using only ~18% of requested CPU!
		snap.PodUsage["prod-payments/"+name] = UsageMetrics{CPUCores: 0.35, MemoryGiB: 1.1}
	}

	for i := 1; i <= 4; i++ {
		name := fmt.Sprintf("ledger-worker-%d", i)
		snap.Pods = append(snap.Pods, Pod{
			Metadata: ObjectMeta{
				Name:      name,
				Namespace: "prod-payments",
				Labels:    map[string]string{"app": "ledger-worker"},
				Annotations: map[string]string{
					"karpenter.sh/do-not-disrupt": "true", // blocks Karpenter consolidation!
				},
			},
			Spec: PodSpec{
				NodeName: fmt.Sprintf("ip-10-0-1-%d.ec2.internal", 16+i),
				Containers: []Container{{
					Name:  "worker",
					Image: "ghcr.io/company/ledger-worker:v2.8.0",
					Resources: ResourceRequirements{
						Requests: map[string]string{"cpu": "4000m", "memory": "8Gi"},
					},
				}},
				Volumes: []Volume{
					{Name: "scratch", EmptyDir: &EmptyDirVolumeSource{}},
				},
			},
			Status: PodStatus{Phase: "Running"},
		})
		snap.PodUsage["prod-payments/"+name] = UsageMetrics{CPUCores: 0.60, MemoryGiB: 2.0}
	}

	// Single-replica prod AI router with missing CPU/Memory requests
	snap.Pods = append(snap.Pods, Pod{
		Metadata: ObjectMeta{
			Name:      "ai-router-1",
			Namespace: "prod-ai",
			Labels:    map[string]string{"app": "ai-router"},
		},
		Spec: PodSpec{
			NodeName: "ip-10-0-2-21.ec2.internal",
			Containers: []Container{{
				Name:      "router",
				Image:     "ghcr.io/company/ai-router:v1.1.0",
				Resources: ResourceRequirements{}, // Missing requests & limits!
			}},
		},
		Status: PodStatus{Phase: "Running"},
	})
	snap.PodUsage["prod-ai/ai-router-1"] = UsageMetrics{CPUCores: 0.45, MemoryGiB: 0.9}

	// Staging & dev-sandbox pods running 24/7 with large requests
	for i := 1; i <= 4; i++ {
		name := fmt.Sprintf("checkout-web-%d", i)
		snap.Pods = append(snap.Pods, Pod{
			Metadata: ObjectMeta{
				Name:      name,
				Namespace: "staging",
				Labels:    map[string]string{"app": "checkout-web"},
			},
			Spec: PodSpec{
				NodeName: fmt.Sprintf("ip-10-0-1-%d.ec2.internal", 20+i),
				Containers: []Container{{
					Name:  "web",
					Image: "ghcr.io/company/checkout-web:staging",
					Resources: ResourceRequirements{
						Requests: map[string]string{"cpu": "2000m", "memory": "4Gi"},
					},
				}},
			},
			Status: PodStatus{Phase: "Running"},
		})
		snap.PodUsage["staging/"+name] = UsageMetrics{CPUCores: 0.12, MemoryGiB: 0.6}
	}

	for i := 1; i <= 3; i++ {
		name := fmt.Sprintf("search-indexer-%d", i)
		snap.Pods = append(snap.Pods, Pod{
			Metadata: ObjectMeta{
				Name:      name,
				Namespace: "dev-sandbox",
				Labels:    map[string]string{"app": "search-indexer"},
			},
			Spec: PodSpec{
				NodeName: "ip-10-0-2-22.ec2.internal",
				Containers: []Container{{
					Name:  "indexer",
					Image: "ghcr.io/company/search-indexer:dev",
					Resources: ResourceRequirements{
						Requests: map[string]string{"cpu": "4000m", "memory": "8Gi"},
					},
				}},
				Volumes: []Volume{{
					Name:                  "index-data",
					PersistentVolumeClaim: &PVCVolumeSource{ClaimName: "dev-index-active"},
				}},
			},
			Status: PodStatus{Phase: "Running"},
		})
		snap.PodUsage["dev-sandbox/"+name] = UsageMetrics{CPUCores: 0.15, MemoryGiB: 1.2}
	}

	// PVCs: 1 mounted, 2 orphaned unattached volumes wasting EBS spend
	snap.PVCs = []PersistentVolumeClaim{
		{
			Metadata: ObjectMeta{Name: "dev-index-active", Namespace: "dev-sandbox"},
			Spec:     PVCSpec{StorageClassName: strPtr("gp3"), Resources: ResourceRequirements{Requests: map[string]string{"storage": "200Gi"}}},
			Status:   PVCStatus{Phase: "Bound", Capacity: map[string]string{"storage": "200Gi"}},
		},
		{
			Metadata: ObjectMeta{Name: "legacy-postgres-data-0", Namespace: "staging"},
			Spec:     PVCSpec{StorageClassName: strPtr("io2"), Resources: ResourceRequirements{Requests: map[string]string{"storage": "1Ti"}}},
			Status:   PVCStatus{Phase: "Bound", Capacity: map[string]string{"storage": "1Ti"}},
		},
		{
			Metadata: ObjectMeta{Name: "abandoned-ml-cache", Namespace: "dev-sandbox"},
			Spec:     PVCSpec{StorageClassName: strPtr("gp3"), Resources: ResourceRequirements{Requests: map[string]string{"storage": "500Gi"}}},
			Status:   PVCStatus{Phase: "Bound", Capacity: map[string]string{"storage": "500Gi"}},
		},
	}

	return snap
}
