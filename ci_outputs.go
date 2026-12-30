package precono

import (
	"strconv"
	"strings"
)

var xmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&apos;",
)

func xmlEscape(text string) string {
	return xmlEscaper.Replace(text)
}

func escapeGitHubMessage(text string) string {
	text = strings.ReplaceAll(text, "%", "%25")
	text = strings.ReplaceAll(text, "\r", "%0D")
	text = strings.ReplaceAll(text, "\n", "%0A")
	return text
}

func escapeGitHubProperty(text string) string {
	text = escapeGitHubMessage(text)
	text = strings.ReplaceAll(text, ":", "%3A")
	text = strings.ReplaceAll(text, ",", "%2C")
	return text
}

func locationStartPosition(location map[string]any) map[string]any {
	rng, ok := location["range"].(map[string]any)
	if !ok {
		return nil
	}
	start, ok := rng["start"].(map[string]any)
	if !ok {
		return nil
	}
	return start
}

func locationArtifactValue(location map[string]any) (any, bool) {
	if location == nil {
		return nil, false
	}
	artifact, present := location["artifact"]
	if !present || artifact == nil {
		return nil, false
	}
	return artifact, true
}

func artifactAsString(location map[string]any) string {
	artifact, ok := locationArtifactValue(location)
	if !ok {
		return ""
	}
	if s, ok := artifact.(string); ok {
		return s
	}
	return ""
}

// ToGitHubAnnotations renders one GitHub Actions annotation line per
// diagnostic.
func ToGitHubAnnotations(diagnostics any) string {
	items, _ := diagnosticMapsFromAny(diagnostics)
	var out strings.Builder
	for _, diagnostic := range items {
		severity := diagnosticString(diagnostic, "severity")
		command := "notice"
		switch severity {
		case "error":
			command = "error"
		case "warning":
			command = "warning"
		}
		props := []string{}
		if location, ok := diagnostic["location"].(map[string]any); ok {
			if artifact, present := locationArtifactValue(location); present {
				props = append(props, "file="+escapeGitHubProperty(toStringValue(artifact)))
			}
			if position := locationStartPosition(location); position != nil {
				if line, ok := intValue(position["line"]); ok && position["line"] != nil {
					props = append(props, "line="+strconv.Itoa(line))
				}
				if column, ok := intValue(position["column"]); ok && position["column"] != nil {
					props = append(props, "col="+strconv.Itoa(column))
				}
			}
		}
		props = append(props, "title="+escapeGitHubProperty(diagnosticString(diagnostic, "code")))
		out.WriteString("::" + command + " " + strings.Join(props, ",") + "::" +
			escapeGitHubMessage(diagnosticString(diagnostic, "message")) + "\n")
	}
	return out.String()
}

func toStringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return numberString(v)
}

func junitLocation(diagnostic map[string]any) string {
	location, ok := diagnostic["location"].(map[string]any)
	if !ok {
		return ""
	}
	pieces := []string{}
	if artifact, present := locationArtifactValue(location); present {
		pieces = append(pieces, toStringValue(artifact))
	}
	if position := locationStartPosition(location); position != nil {
		if line, ok := intValue(position["line"]); ok && position["line"] != nil {
			pieces = append(pieces, strconv.Itoa(line))
			if column, ok := intValue(position["column"]); ok && position["column"] != nil {
				pieces = append(pieces, strconv.Itoa(column))
			}
		}
	}
	return strings.Join(pieces, ":")
}

func junitClassName(diagnostic map[string]any) string {
	location, ok := diagnostic["location"].(map[string]any)
	if !ok {
		return "precono"
	}
	artifact, present := locationArtifactValue(location)
	if !present {
		return "precono"
	}
	return toStringValue(artifact)
}

// ToJUnit renders diagnostics as a JUnit XML testsuite.
func ToJUnit(diagnostics any) string {
	items, _ := diagnosticMapsFromAny(diagnostics)
	failures := 0
	for _, diagnostic := range items {
		if diagnosticString(diagnostic, "severity") == "error" {
			failures++
		}
	}
	skipped := len(items) - failures
	lines := []string{
		`<testsuite name="precono" tests="` + strconv.Itoa(len(items)) +
			`" failures="` + strconv.Itoa(failures) +
			`" skipped="` + strconv.Itoa(skipped) + `">`,
	}
	for _, diagnostic := range items {
		classname := junitClassName(diagnostic)
		lines = append(lines, `  <testcase classname="`+xmlEscape(classname)+
			`" name="`+xmlEscape(diagnosticString(diagnostic, "code"))+`">`)
		severity := diagnosticString(diagnostic, "severity")
		message := diagnosticString(diagnostic, "message")
		if severity == "error" {
			lines = append(lines, `    <failure message="`+xmlEscape(message)+
				`" type="`+xmlEscape(severity)+`">`+xmlEscape(junitLocation(diagnostic))+`</failure>`)
		} else {
			lines = append(lines, `    <skipped message="`+xmlEscape(message)+`"/>`)
		}
		lines = append(lines, "  </testcase>")
	}
	lines = append(lines, "</testsuite>")
	return strings.Join(lines, "\n") + "\n"
}

// ToCheckstyle renders diagnostics as Checkstyle XML.
func ToCheckstyle(diagnostics any) string {
	items, _ := diagnosticMapsFromAny(diagnostics)
	lines := []string{
		`<?xml version="1.0" encoding="utf-8"?>`,
		`<checkstyle version="4.3">`,
	}
	for _, diagnostic := range items {
		location, _ := diagnostic["location"].(map[string]any)
		artifact := ""
		if location != nil {
			artifact = artifactAsString(location)
		}
		lines = append(lines, `  <file name="`+xmlEscape(artifact)+`">`)
		attributes := []string{}
		if location != nil {
			if position := locationStartPosition(location); position != nil {
				if line, ok := intValue(position["line"]); ok && position["line"] != nil {
					attributes = append(attributes, `line="`+strconv.Itoa(line)+`"`)
				}
				if column, ok := intValue(position["column"]); ok && position["column"] != nil {
					attributes = append(attributes, `column="`+strconv.Itoa(column)+`"`)
				}
			}
		}
		severity := diagnosticString(diagnostic, "severity")
		message := diagnosticString(diagnostic, "message")
		attributes = append(attributes, `severity="`+xmlEscape(severity)+`"`)
		attributes = append(attributes, `message="`+xmlEscape(message)+`"`)
		attributes = append(attributes, `source="`+xmlEscape("precono."+diagnosticString(diagnostic, "code"))+`"`)
		lines = append(lines, "    <error "+strings.Join(attributes, " ")+" />")
		lines = append(lines, "  </file>")
	}
	lines = append(lines, "</checkstyle>")
	return strings.Join(lines, "\n") + "\n"
}

func codeClimateSeverity(severity string) string {
	switch severity {
	case "error":
		return "major"
	case "warning":
		return "minor"
	default:
		return "info"
	}
}

// ToCodeClimate renders diagnostics as canonical JSON of Code Climate issues
// plus a trailing newline.
func ToCodeClimate(diagnostics any) string {
	items, _ := diagnosticMapsFromAny(diagnostics)
	issues := make([]any, 0, len(items))
	for _, diagnostic := range items {
		location, _ := diagnostic["location"].(map[string]any)
		path := ""
		line := 1
		if location != nil {
			path = artifactAsString(location)
			if position := locationStartPosition(location); position != nil {
				if v, ok := intValue(position["line"]); ok && position["line"] != nil {
					line = v
				}
			}
		}
		severity := diagnosticString(diagnostic, "severity")
		categories := []any{"Style"}
		if severity == "error" {
			categories = []any{"Bug"}
		}
		fingerprint, _ := contentKeyFromMap(diagnostic, nil)
		issues = append(issues, map[string]any{
			"type":        "issue",
			"check_name":  diagnosticString(diagnostic, "code"),
			"description": diagnosticString(diagnostic, "message"),
			"categories":  categories,
			"severity":    codeClimateSeverity(severity),
			"location": map[string]any{
				"path":  path,
				"lines": map[string]any{"begin": line, "end": line},
			},
			"fingerprint": fingerprint,
		})
	}
	text, err := CanonicalJSON(issues)
	if err != nil {
		return ""
	}
	return text + "\n"
}
