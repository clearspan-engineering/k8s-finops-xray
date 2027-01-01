package k8s

import (
	"math"
	"testing"
)

func TestParseCPUCores(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"", 0},
		{"500m", 0.5},
		{"2", 2.0},
		{"1.5", 1.5},
		{"250000u", 0.25},
		{"1000000000n", 1.0},
		{"1k", 1000.0},
	}

	for _, tc := range tests {
		got, err := ParseCPUCores(tc.in)
		if err != nil {
			t.Fatalf("ParseCPUCores(%q) unexpected err: %v", tc.in, err)
		}
		if math.Abs(got-tc.want) > 1e-6 {
			t.Errorf("ParseCPUCores(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	invalid := []string{"NaN", "Inf", "-1", "-500m", "NaNm", "Infm", "abc"}
	for _, in := range invalid {
		if _, err := ParseCPUCores(in); err == nil {
			t.Errorf("ParseCPUCores(%q) expected error, got nil", in)
		}
	}
}

func TestParseBytesGiB(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"", 0},
		{"1Gi", 1.0},
		{"512Mi", 0.5},
		{"1048576Ki", 1.0},
		{"1Ti", 1024.0},
		{"1073741824", 1.0},
		{"1Ei", 1024.0 * 1024.0 * 1024.0},
	}

	for _, tc := range tests {
		got, err := ParseBytesGiB(tc.in)
		if err != nil {
			t.Fatalf("ParseBytesGiB(%q) unexpected err: %v", tc.in, err)
		}
		if math.Abs(got-tc.want) > 1e-3 {
			t.Errorf("ParseBytesGiB(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	invalid := []string{"NaN", "NaNGi", "InfGi", "-4Gi", "-100", "bad"}
	for _, in := range invalid {
		if _, err := ParseBytesGiB(in); err == nil {
			t.Errorf("ParseBytesGiB(%q) expected error, got nil", in)
		}
	}
}
