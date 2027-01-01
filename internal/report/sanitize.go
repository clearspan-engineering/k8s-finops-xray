package report

import (
	"regexp"
	"strings"
	"unicode"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

func sanitizeTerminal(s string) string {
	clean := ansiEscapeRe.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(clean))
	for _, r := range clean {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func sanitizeMarkdown(s string) string {
	clean := sanitizeTerminal(s)
	clean = strings.ReplaceAll(clean, "`", "'")
	clean = strings.ReplaceAll(clean, "|", "\\|")
	return clean
}
