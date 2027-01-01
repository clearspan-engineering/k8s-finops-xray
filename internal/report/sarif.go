package report

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/clearspan-engineering/k8s-finops-xray/internal/analyzer"
)

type sarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string       `json:"id"`
	ShortDescription sarifMessage `json:"shortDescription"`
	Help             sarifMessage `json:"help"`
}

type sarifResult struct {
	RuleID  string       `json:"ruleId"`
	Level   string       `json:"level"`
	Message sarifMessage `json:"message"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

// RenderSARIF outputs findings in SARIF v2.1.0 format for GitHub Code Scanning & CI dashboards.
func RenderSARIF(w io.Writer, rep analyzer.Report) error {
	rules := make([]sarifRule, 0, len(rep.Findings))
	results := make([]sarifResult, 0, len(rep.Findings))
	seen := map[string]bool{}

	for _, f := range rep.Findings {
		if !seen[f.ID] {
			seen[f.ID] = true
			rules = append(rules, sarifRule{
				ID:               f.ID,
				ShortDescription: sarifMessage{Text: f.Category},
				Help:             sarifMessage{Text: f.Recommendation},
			})
		}

		level := "note"
		switch f.Severity {
		case analyzer.SeverityCritical, analyzer.SeverityHigh:
			level = "error"
		case analyzer.SeverityMedium:
			level = "warning"
		}

		msg := fmt.Sprintf("%s — %s Fix: %s", f.Title, f.Detail, f.Recommendation)
		results = append(results, sarifResult{
			RuleID:  f.ID,
			Level:   level,
			Message: sarifMessage{Text: msg},
		})
	}

	log := sarifLog{
		Version: "2.1.0",
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           "k8s-finops-xray",
						Version:        rep.ToolVersion,
						InformationURI: "https://github.com/clearspan-engineering/k8s-finops-xray",
						Rules:          rules,
					},
				},
				Results: results,
			},
		},
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(log)
}
