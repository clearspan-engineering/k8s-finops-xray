package k8s

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func parseNonNegativeFinite(numStr, raw, kind string) (float64, error) {
	v, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s quantity %q: %w", kind, raw, err)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, fmt.Errorf("invalid non-finite or negative %s quantity %q", kind, raw)
	}
	return v, nil
}

// ParseCPUCores parses standard Kubernetes CPU quantities (e.g. "250m", "2", "1.5", "500000u", "1000000n", "2k")
// and returns the equivalent number of vCPU cores.
func ParseCPUCores(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}

	suffixes := []struct {
		suffix string
		mult   float64
	}{
		{"n", 1e-9},
		{"u", 1e-6},
		{"m", 1e-3},
		{"k", 1e3},
		{"M", 1e6},
		{"G", 1e9},
	}

	for _, item := range suffixes {
		if strings.HasSuffix(s, item.suffix) {
			v, err := parseNonNegativeFinite(strings.TrimSuffix(s, item.suffix), raw, "CPU")
			if err != nil {
				return 0, err
			}
			return v * item.mult, nil
		}
	}

	return parseNonNegativeFinite(s, raw, "CPU")
}

// ParseBytesGiB parses standard Kubernetes memory/storage quantities (e.g. "512Mi", "4Gi", "1Ti", "1Ei", "500M", "1073741824")
// and returns the size in gibibytes (GiB).
func ParseBytesGiB(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}

	const giB = 1024.0 * 1024.0 * 1024.0

	binarySuffixes := []struct {
		suffix string
		mult   float64
	}{
		{"Ki", 1024.0},
		{"Mi", 1024.0 * 1024.0},
		{"Gi", giB},
		{"Ti", giB * 1024.0},
		{"Pi", giB * 1024.0 * 1024.0},
		{"Ei", giB * 1024.0 * 1024.0 * 1024.0},
	}

	for _, b := range binarySuffixes {
		if strings.HasSuffix(s, b.suffix) {
			v, err := parseNonNegativeFinite(strings.TrimSuffix(s, b.suffix), raw, "memory")
			if err != nil {
				return 0, err
			}
			return (v * b.mult) / giB, nil
		}
	}

	decimalSuffixes := []struct {
		suffix string
		mult   float64
	}{
		{"k", 1e3},
		{"K", 1e3},
		{"M", 1e6},
		{"G", 1e9},
		{"T", 1e12},
		{"P", 1e15},
		{"E", 1e18},
	}

	for _, d := range decimalSuffixes {
		if strings.HasSuffix(s, d.suffix) {
			v, err := parseNonNegativeFinite(strings.TrimSuffix(s, d.suffix), raw, "memory")
			if err != nil {
				return 0, err
			}
			return (v * d.mult) / giB, nil
		}
	}

	v, err := parseNonNegativeFinite(s, raw, "memory")
	if err != nil {
		return 0, err
	}
	return v / giB, nil
}
