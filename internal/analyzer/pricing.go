package analyzer

import (
	"fmt"
	"strings"
)

const HoursPerMonth = 730.0

// PricingProfile holds reference on-demand unit rates for monthly spend modeling.
type PricingProfile struct {
	Provider       string  `json:"provider"`
	CPUCoreHourUSD float64 `json:"cpuCoreHourUsd"`
	MemGiBHourUSD  float64 `json:"memGibHourUsd"`
	StorageGiBMo   float64 `json:"storageGibMonthUsd"`
}

// ValidateProvider returns a PricingProfile for aws/eks, gcp/gke, or azure/aks, or an error on unknown input.
func ValidateProvider(provider string) (PricingProfile, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", "aws", "eks":
		return PricingProfile{
			Provider:       "aws",
			CPUCoreHourUSD: 0.031,
			MemGiBHourUSD:  0.0042,
			StorageGiBMo:   0.10,
		}, nil
	case "gcp", "gke":
		return PricingProfile{
			Provider:       "gcp",
			CPUCoreHourUSD: 0.032,
			MemGiBHourUSD:  0.0043,
			StorageGiBMo:   0.10,
		}, nil
	case "azure", "aks":
		return PricingProfile{
			Provider:       "azure",
			CPUCoreHourUSD: 0.033,
			MemGiBHourUSD:  0.0044,
			StorageGiBMo:   0.11,
		}, nil
	default:
		return PricingProfile{}, fmt.Errorf("unsupported provider %q (expected aws, gcp, or azure)", provider)
	}
}

// PricingForProvider returns conservative blended on-demand reference rates by cloud provider (defaults to aws).
func PricingForProvider(provider string) PricingProfile {
	p, err := ValidateProvider(provider)
	if err != nil {
		p, _ = ValidateProvider("aws")
	}
	return p
}

func (p PricingProfile) MonthlyComputeUSD(cpuCores, memGiB float64) float64 {
	return (cpuCores*p.CPUCoreHourUSD + memGiB*p.MemGiBHourUSD) * HoursPerMonth
}
