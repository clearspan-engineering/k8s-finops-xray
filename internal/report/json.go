package report

import (
	"encoding/json"
	"io"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/analyzer"
)

// RenderJSON encodes the structured Report as pretty-printed JSON.
func RenderJSON(w io.Writer, rep analyzer.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}
