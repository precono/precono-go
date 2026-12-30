package precono

import (
	"strings"
)

var (
	sarifLevels = map[string]string{
		"error":   "error",
		"warning": "warning",
		"info":    "note",
		"hint":    "note",
	}
	lspSeverities = map[string]int{
		"error":   1,
		"warning": 2,
		"info":    3,
		"hint":    4,
	}
	otlpSeverities = map[string][2]any{
		"error":   {17, "ERROR"},
		"warning": {13, "WARN"},
		"info":    {9, "INFO"},
		"hint":    {5, "DEBUG"},
	}
)

func regionOf(rng map[string]any) map[string]any {
	region := map[string]any{}
	for _, endName := range []string{"start", "end"} {
		position, ok := rng[endName].(map[string]any)
		if !ok {
			continue
		}
		if line, present := position["line"]; present && line != nil {
			if v, ok := intValue(line); ok {
				region[endName+"Line"] = v
			}
		}
		if column, present := position["column"]; present && column != nil {
			if v, ok := intValue(column); ok {
				region[endName+"Column"] = v
			}
		}
	}
	return region
}

func physicalLocation(location map[string]any) map[string]any {
	physical := map[string]any{}
	if artifact, present := location["artifact"]; present && artifact != nil {
		physical["artifactLocation"] = map[string]any{"uri": artifact}
	}
	if rng, ok := location["range"].(map[string]any); ok {
		region := regionOf(rng)
		if len(region) > 0 {
			physical["region"] = region
		}
	}
	return physical
}

func diagnosticString(m map[string]any, key string) string {
	s, _ := mapString(m, key)
	return s
}

// ToSARIF projects diagnostics into a SARIF 2.1.0 log.
func ToSARIF(diagnostics any) map[string]any {
	items, _ := diagnosticMapsFromAny(diagnostics)
	rules := []any{}
	seen := map[string]bool{}
	for _, diagnostic := range items {
		code := diagnosticString(diagnostic, "code")
		if seen[code] {
			continue
		}
		seen[code] = true
		rules = append(rules, map[string]any{
			"id":               code,
			"shortDescription": map[string]any{"text": diagnosticString(diagnostic, "message")},
		})
	}

	results := []any{}
	for _, diagnostic := range items {
		code := diagnosticString(diagnostic, "code")
		fingerprint, _ := contentKeyFromMap(diagnostic, nil)
		result := map[string]any{
			"ruleId":  code,
			"level":   sarifLevels[diagnosticString(diagnostic, "severity")],
			"message": map[string]any{"text": diagnosticString(diagnostic, "message")},
			"partialFingerprints": map[string]any{
				"precono/v1": fingerprint,
			},
		}
		location, hasLocation := diagnostic["location"].(map[string]any)
		if hasLocation {
			result["locations"] = []any{
				map[string]any{"physicalLocation": physicalLocation(location)},
			}
		}
		if fix, ok := diagnostic["fix"].(map[string]any); ok {
			changes := []any{}
			for _, rawEdit := range asSlice(fix["edits"]) {
				edit, ok := rawEdit.(map[string]any)
				if !ok {
					continue
				}
				editLocation, ok := edit["location"].(map[string]any)
				if !ok {
					continue
				}
				var artifact any
				if v, present := editLocation["artifact"]; present && v != nil {
					artifact = v
				} else if hasLocation {
					if v, present := location["artifact"]; present && v != nil {
						artifact = v
					}
				}
				if artifact == nil {
					continue
				}
				var replacementText any = ""
				if v, present := edit["replacement"]; present {
					replacementText = v
				}
				replacement := map[string]any{
					"insertedContent": map[string]any{"text": replacementText},
				}
				if editRange, ok := editLocation["range"].(map[string]any); ok {
					region := regionOf(editRange)
					if len(region) > 0 {
						replacement["deletedRegion"] = region
					}
				}
				changes = append(changes, map[string]any{
					"artifactLocation": map[string]any{"uri": artifact},
					"replacements":     []any{replacement},
				})
			}
			if len(changes) > 0 {
				result["fixes"] = []any{
					map[string]any{"artifactChanges": changes},
				}
			}
		}
		results = append(results, result)
	}

	return map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []any{
			map[string]any{
				"tool": map[string]any{
					"driver": map[string]any{
						"name":           "precono",
						"informationUri": "https://www.precono.org",
						"rules":          rules,
					},
				},
				"results": results,
			},
		},
	}
}

func asSlice(v any) []any {
	if v == nil {
		return nil
	}
	if arr, ok := v.([]any); ok {
		return arr
	}
	return nil
}

func utf16Length(text string) int {
	total := 0
	for _, r := range text {
		if r > 0xFFFF {
			total += 2
		} else {
			total++
		}
	}
	return total
}

func positionToLSP(position, location map[string]any, documents map[string]string) (int, int) {
	artifact, _ := mapString(location, "artifact")
	if text, ok := documents[artifact]; ok {
		if offsetRaw, present := position["offset"]; present && offsetRaw != nil {
			normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
			runes := []rune(normalized)
			offset, _ := intValue(offsetRaw)
			if offset < 0 {
				offset = 0
			}
			if offset > len(runes) {
				offset = len(runes)
			}
			prefix := runes[:offset]
			line := 0
			lastNewline := -1
			for i, r := range prefix {
				if r == '\n' {
					line++
					lastNewline = i
				}
			}
			segment := string(prefix[lastNewline+1:])
			return line, utf16Length(segment)
		}
	}
	if lineRaw, present := position["line"]; present && lineRaw != nil {
		line, _ := intValue(lineRaw)
		character := 0
		if columnRaw, present := position["column"]; present && columnRaw != nil {
			column, _ := intValue(columnRaw)
			character = column - 1
		}
		return line - 1, character
	}
	return 0, 0
}

func lspRange(rng, location map[string]any, documents map[string]string) map[string]any {
	start, _ := rng["start"].(map[string]any)
	if start == nil {
		start = map[string]any{}
	}
	end, _ := rng["end"].(map[string]any)
	if end == nil {
		end = map[string]any{}
	}
	startLine, startChar := positionToLSP(start, location, documents)
	endLine, endChar := positionToLSP(end, location, documents)
	return map[string]any{
		"start": map[string]any{"line": startLine, "character": startChar},
		"end":   map[string]any{"line": endLine, "character": endChar},
	}
}

// ToLSP projects diagnostics into LSP 3.17 Diagnostic objects. Diagnostics
// whose location has no range are omitted.
func ToLSP(diagnostics any, documents map[string]string) []map[string]any {
	if documents == nil {
		documents = map[string]string{}
	}
	items, _ := diagnosticMapsFromAny(diagnostics)
	projected := []map[string]any{}
	for _, diagnostic := range items {
		location, ok := diagnostic["location"].(map[string]any)
		if !ok {
			continue
		}
		rng, ok := location["range"].(map[string]any)
		if !ok {
			continue
		}
		projected = append(projected, map[string]any{
			"range":    lspRange(rng, location, documents),
			"severity": lspSeverities[diagnosticString(diagnostic, "severity")],
			"code":     diagnosticString(diagnostic, "code"),
			"source":   diagnosticString(diagnostic, "source"),
			"message":  diagnosticString(diagnostic, "message"),
		})
	}
	return projected
}

// ToLSPCodeActions projects diagnostic fixes into LSP quickfix code actions.
func ToLSPCodeActions(diagnostics any, documents map[string]string) []map[string]any {
	if documents == nil {
		documents = map[string]string{}
	}
	items, _ := diagnosticMapsFromAny(diagnostics)
	actions := []map[string]any{}
	for _, diagnostic := range items {
		fix, ok := diagnostic["fix"].(map[string]any)
		if !ok {
			continue
		}
		changes := map[string][]any{}
		order := []string{}
		for _, rawEdit := range asSlice(fix["edits"]) {
			edit, ok := rawEdit.(map[string]any)
			if !ok {
				continue
			}
			editLocation, ok := edit["location"].(map[string]any)
			if !ok {
				continue
			}
			artifact, ok := mapString(editLocation, "artifact")
			if !ok {
				continue
			}
			rng, ok := editLocation["range"].(map[string]any)
			if !ok {
				continue
			}
			var newText any = ""
			if v, present := edit["replacement"]; present {
				newText = v
			}
			if _, seen := changes[artifact]; !seen {
				order = append(order, artifact)
			}
			changes[artifact] = append(changes[artifact], map[string]any{
				"range":   lspRange(rng, editLocation, documents),
				"newText": newText,
			})
		}
		if len(changes) == 0 {
			continue
		}
		orderedChanges := map[string]any{}
		for _, artifact := range order {
			orderedChanges[artifact] = changes[artifact]
		}
		actions = append(actions, map[string]any{
			"title": "Apply fix for " + diagnosticString(diagnostic, "code"),
			"kind":  "quickfix",
			"edit":  map[string]any{"changes": orderedChanges},
		})
	}
	return actions
}

func stringAttribute(key string, value any) map[string]any {
	return map[string]any{"key": key, "value": map[string]any{"stringValue": value}}
}

func intAttribute(key string, value any) map[string]any {
	return map[string]any{"key": key, "value": map[string]any{"intValue": numberString(value)}}
}

// ToOTLP projects diagnostics into OTLP JSON log records.
func ToOTLP(diagnostics any) map[string]any {
	items, _ := diagnosticMapsFromAny(diagnostics)
	records := []any{}
	for _, diagnostic := range items {
		severity := diagnosticString(diagnostic, "severity")
		severityPair := otlpSeverities[severity]
		attributes := []any{}
		for _, pair := range [][2]string{
			{"code", "precono.code"},
			{"severity", "precono.severity"},
			{"source", "precono.source"},
			{"correlation_id", "precono.correlation_id"},
		} {
			if value, present := diagnostic[pair[0]]; present && value != nil {
				attributes = append(attributes, stringAttribute(pair[1], value))
			}
		}
		if location, ok := diagnostic["location"].(map[string]any); ok {
			for _, pair := range [][2]string{
				{"artifact", "precono.location.artifact"},
				{"pointer", "precono.location.pointer"},
				{"pointer_scheme", "precono.location.pointer_scheme"},
				{"symbol", "precono.location.symbol"},
			} {
				if value, present := location[pair[0]]; present && value != nil {
					attributes = append(attributes, stringAttribute(pair[1], value))
				}
			}
			if rng, ok := location["range"].(map[string]any); ok {
				for _, endName := range []string{"start", "end"} {
					position, ok := rng[endName].(map[string]any)
					if !ok {
						continue
					}
					for _, coordinate := range []string{"offset", "line", "column"} {
						if value, present := position[coordinate]; present && value != nil {
							attributes = append(attributes, intAttribute(
								"precono.location.range."+endName+"."+coordinate, value))
						}
					}
				}
			}
		}
		records = append(records, map[string]any{
			"severityNumber": severityPair[0],
			"severityText":   severityPair[1],
			"body":           map[string]any{"stringValue": diagnosticString(diagnostic, "message")},
			"attributes":     attributes,
		})
	}
	return map[string]any{
		"resourceLogs": []any{
			map[string]any{
				"resource": map[string]any{
					"attributes": []any{
						map[string]any{
							"key":   "service.name",
							"value": map[string]any{"stringValue": "precono"},
						},
					},
				},
				"scopeLogs": []any{
					map[string]any{
						"scope":      map[string]any{"name": "precono"},
						"logRecords": records,
					},
				},
			},
		},
	}
}
