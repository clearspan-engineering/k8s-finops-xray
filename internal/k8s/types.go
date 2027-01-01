package k8s

// ClusterSnapshot holds all read-only Kubernetes objects required for a FinOps & Cluster Rightsizing X-Ray.
type ClusterSnapshot struct {
	ClusterName        string                  `json:"clusterName"`
	Source             string                  `json:"source"` // "live", "snapshot", or "demo"
	NamespaceScope     string                  `json:"namespaceScope,omitempty"`
	CollectionWarnings []string                `json:"collectionWarnings,omitempty"`
	Nodes              []Node                  `json:"nodes"`
	Pods               []Pod                   `json:"pods"`
	Deployments        []Deployment            `json:"deployments"`
	StatefulSets       []StatefulSet           `json:"statefulSets"`
	PDBs               []PodDisruptionBudget   `json:"pdbs"`
	PVCs               []PersistentVolumeClaim `json:"pvcs"`
	PodUsage           map[string]UsageMetrics `json:"podUsage,omitempty"` // key: "namespace/podName"
}

type UsageMetrics struct {
	CPUCores  float64 `json:"cpuCores"`
	MemoryGiB float64 `json:"memoryGiB"`
}

type OwnerReference struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type ObjectMeta struct {
	Name            string            `json:"name"`
	Namespace       string            `json:"namespace,omitempty"`
	Labels          map[string]string `json:"labels,omitempty"`
	Annotations     map[string]string `json:"annotations,omitempty"`
	OwnerReferences []OwnerReference  `json:"ownerReferences,omitempty"`
}

type Node struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     NodeSpec   `json:"spec"`
	Status   NodeStatus `json:"status"`
}

type NodeSpec struct {
	Unschedulable bool `json:"unschedulable,omitempty"`
}

type NodeCondition struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

type NodeStatus struct {
	Allocatable map[string]string `json:"allocatable"`
	Capacity    map[string]string `json:"capacity"`
	NodeInfo    NodeSystemInfo    `json:"nodeInfo"`
	Conditions  []NodeCondition   `json:"conditions,omitempty"`
}

type NodeSystemInfo struct {
	Architecture    string `json:"architecture"`
	KubeletVersion  string `json:"kubeletVersion"`
	OperatingSystem string `json:"operatingSystem"`
}

type Pod struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     PodSpec    `json:"spec"`
	Status   PodStatus  `json:"status"`
}

type PodSpec struct {
	NodeName       string      `json:"nodeName,omitempty"`
	InitContainers []Container `json:"initContainers,omitempty"`
	Containers     []Container `json:"containers"`
	Volumes        []Volume    `json:"volumes,omitempty"`
}

type Container struct {
	Name          string               `json:"name"`
	Image         string               `json:"image"`
	RestartPolicy string               `json:"restartPolicy,omitempty"`
	Resources     ResourceRequirements `json:"resources"`
	Ports         []ContainerPort      `json:"ports,omitempty"`
}

type ContainerPort struct {
	ContainerPort int `json:"containerPort"`
	HostPort      int `json:"hostPort,omitempty"`
}

type ResourceRequirements struct {
	Requests map[string]string `json:"requests,omitempty"`
	Limits   map[string]string `json:"limits,omitempty"`
}

type Volume struct {
	Name                  string                `json:"name"`
	EmptyDir              *EmptyDirVolumeSource `json:"emptyDir,omitempty"`
	HostPath              *HostPathVolumeSource `json:"hostPath,omitempty"`
	PersistentVolumeClaim *PVCVolumeSource      `json:"persistentVolumeClaim,omitempty"`
}

type EmptyDirVolumeSource struct {
	Medium string `json:"medium,omitempty"`
}

type HostPathVolumeSource struct {
	Path string `json:"path,omitempty"`
}

type PVCVolumeSource struct {
	ClaimName string `json:"claimName"`
}

type PodStatus struct {
	Phase string `json:"phase"`
}

type Deployment struct {
	Metadata ObjectMeta     `json:"metadata"`
	Spec     DeploymentSpec `json:"spec"`
}

type DeploymentSpec struct {
	Replicas *int32          `json:"replicas,omitempty"`
	Selector *LabelSelector  `json:"selector,omitempty"`
	Template PodTemplateSpec `json:"template"`
}

type StatefulSet struct {
	Metadata ObjectMeta      `json:"metadata"`
	Spec     StatefulSetSpec `json:"spec"`
}

type StatefulSetSpec struct {
	Replicas *int32          `json:"replicas,omitempty"`
	Selector *LabelSelector  `json:"selector,omitempty"`
	Template PodTemplateSpec `json:"template"`
}

type PodTemplateSpec struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     PodSpec    `json:"spec"`
}

type LabelSelector struct {
	MatchLabels map[string]string `json:"matchLabels,omitempty"`
}

type PodDisruptionBudget struct {
	Metadata ObjectMeta              `json:"metadata"`
	Spec     PodDisruptionBudgetSpec `json:"spec"`
}

type PodDisruptionBudgetSpec struct {
	Selector *LabelSelector `json:"selector,omitempty"`
}

type PersistentVolumeClaim struct {
	Metadata ObjectMeta `json:"metadata"`
	Spec     PVCSpec    `json:"spec"`
	Status   PVCStatus  `json:"status"`
}

type PVCSpec struct {
	StorageClassName *string              `json:"storageClassName,omitempty"`
	Resources        ResourceRequirements `json:"resources"`
}

type PVCStatus struct {
	Phase    string            `json:"phase"`
	Capacity map[string]string `json:"capacity,omitempty"`
}
