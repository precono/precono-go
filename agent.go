package precono

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

func sanitizeAgentMessage(message string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return ' '
		}
		return r
	}, message)
}

func positionSuffix(start *Position) string {
	if start == nil {
		return ""
	}
	if start.Line != nil {
		suffix := ":" + strconv.Itoa(*start.Line)
		if start.Column != nil {
			suffix += ":" + strconv.Itoa(*start.Column)
		}
		return suffix
	}
	if start.Offset != nil {
		return "+" + strconv.Itoa(*start.Offset)
	}
	return ""
}

func renderAgentDiagnostic(d Diagnostic) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- [%s] %s: %s\n", d.Severity, d.Code, sanitizeAgentMessage(d.Message))
	if d.Location != nil {
		artifact := "<unknown>"
		if d.Location.Artifact != nil && *d.Location.Artifact != "" {
			artifact = *d.Location.Artifact
		}
		var start *Position
		if d.Location.Range != nil {
			start = d.Location.Range.Start
		}
		b.WriteString("  at " + artifact + positionSuffix(start) + "\n")
	}
	if d.Fix != nil {
		if applicability, ok := mapString(d.Fix, "applicability"); ok {
			b.WriteString("  fix(" + applicability + ")")
			if rationale, ok := mapString(d.Fix, "rationale"); ok && rationale != "" {
				b.WriteString(": " + rationale)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func renderAgentContext(diagnostics []*Diagnostic, total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "precono diagnostics: %d of %d\n", len(diagnostics), total)
	for _, d := range diagnostics {
		b.WriteString(renderAgentDiagnostic(*d))
	}
	return b.String()
}

func agentTokenCount(text string) int {
	return (utf8.RuneCountInString(text) + 3) / 4
}

// ToAgentContext renders a deterministic text projection of diagnostics for
// agent contexts, with an optional token budget measured in Unicode scalar
// values.
func ToAgentContext(diagnostics any, budget ...int) (string, error) {
	items, err := asDiagnosticList(diagnostics)
	if err != nil {
		return "", err
	}
	total := len(items)
	if len(budget) == 0 {
		return renderAgentContext(items, total), nil
	}
	limit := budget[0]
	shown := 0
	for count := 0; count <= total; count++ {
		text := renderAgentContext(items[:count], total)
		if agentTokenCount(text) <= limit {
			shown = count
		}
	}
	return renderAgentContext(items[:shown], total), nil
}
