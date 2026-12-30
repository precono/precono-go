package precono

import "strings"

// FromSarif ingests SARIF 2.1.0 logs into a Precono Diagnostics payload
// (schema_version 0.3.0). The input may be a single SARIF log object or an
// array of log objects. Non-object entries and logs without a runs array
// contribute no diagnostics; results whose kind is pass or notApplicable are
// skipped.
func FromSarif(sarif any) map[string]any {
	logs := []any{sarif}
	if items, ok := sarif.([]any); ok {
		logs = items
	}
	diagnostics := []any{}
	for _, logRaw := range logs {
		log, ok := logRaw.(map[string]any)
		if !ok {
			continue
		}
		runs, ok := mapSlice(log, "runs")
		if !ok {
			continue
		}
		for _, run := range runs {
			diagnostics = append(diagnostics, mapRun(run)...)
		}
	}
	return map[string]any{
		"schema_version": SchemaVersion,
		"diagnostics":    diagnostics,
	}
}

// normalizeIdentifier normalizes a SARIF source or rule identifier to a
// Precono code/source spelling. ASCII alphanumerics are kept (lowercased or
// uppercased), each run of other characters collapses to a single underscore,
// and leading/trailing underscores are trimmed. Empty results fall back to
// "sarif" / "SARIF_UNKNOWN"; a result not starting with the expected letter
// case is prefixed with "sarif_" / "SARIF_".
func normalizeIdentifier(raw string, lower bool) string {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z':
			if !lower {
				r -= 'a' - 'A'
			}
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			if lower {
				r += 'a' - 'A'
			}
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
				b.WriteByte('_')
			}
		}
	}
	trimmed := strings.Trim(b.String(), "_")
	if lower {
		if trimmed == "" {
			return "sarif"
		}
		if trimmed[0] < 'a' || trimmed[0] > 'z' {
			return "sarif_" + trimmed
		}
		return trimmed
	}
	if trimmed == "" {
		return "SARIF_UNKNOWN"
	}
	if trimmed[0] < 'A' || trimmed[0] > 'Z' {
		return "SARIF_" + trimmed
	}
	return trimmed
}

// positiveInt returns a JSON integer value when it is at least 1.
func positiveInt(v any) (int, bool) {
	n, ok := intValue(v)
	if !ok || n < 1 {
		return 0, false
	}
	return n, true
}

// sarifArtifactURI extracts a non-empty artifactLocation.uri string.
func sarifArtifactURI(container map[string]any) string {
	artifact, ok := mapMap(container, "artifactLocation")
	if !ok {
		return ""
	}
	uri, _ := mapString(artifact, "uri")
	return uri
}

// mapRegion maps a SARIF region to a Precono range. A region needs a positive
// integer startLine; end falls back to the start line, and the end column
// falls back to the start column when the end line equals the start line.
func mapRegion(regionRaw any) map[string]any {
	region, ok := regionRaw.(map[string]any)
	if !ok {
		return nil
	}
	startLine, ok := positiveInt(region["startLine"])
	if !ok {
		return nil
	}
	startColumn, hasStartColumn := positiveInt(region["startColumn"])
	endLine, hasEndLine := positiveInt(region["endLine"])
	endColumn, hasEndColumn := positiveInt(region["endColumn"])
	start := map[string]any{"line": startLine}
	if hasStartColumn {
		start["column"] = startColumn
	}
	resolvedEndLine := startLine
	if hasEndLine {
		resolvedEndLine = endLine
	}
	end := map[string]any{"line": resolvedEndLine}
	if hasEndColumn {
		end["column"] = endColumn
	} else if (!hasEndLine || endLine == startLine) && hasStartColumn {
		end["column"] = startColumn
	}
	return map[string]any{
		"start": start,
		"end":   end,
	}
}

// mapLocation maps a SARIF physicalLocation to a Precono location, or nil when
// it carries neither an artifact URI nor a valid region.
func mapLocation(physicalRaw any) map[string]any {
	physical, ok := physicalRaw.(map[string]any)
	if !ok {
		return nil
	}
	location := map[string]any{}
	if uri := sarifArtifactURI(physical); uri != "" {
		location["artifact"] = uri
	}
	if rng := mapRegion(physical["region"]); rng != nil {
		location["range"] = rng
	}
	if len(location) == 0 {
		return nil
	}
	return location
}

// messageText returns the first non-empty string among a SARIF message
// object's text and markdown fields.
func messageText(messageRaw any) (string, bool) {
	message, ok := messageRaw.(map[string]any)
	if !ok {
		return "", false
	}
	for _, key := range []string{"text", "markdown"} {
		if s, ok := message[key].(string); ok && s != "" {
			return s, true
		}
	}
	return "", false
}

func levelToSeverity(level string) string {
	switch level {
	case "error":
		return "error"
	case "warning":
		return "warning"
	case "note":
		return "info"
	case "none":
		return "hint"
	default:
		return "warning"
	}
}

// mapFix maps the first SARIF fix of a result to a Precono fix. It returns nil
// when the result has no fix or the fix has no valid edits.
func mapFix(result map[string]any) map[string]any {
	fixes, ok := mapSlice(result, "fixes")
	if !ok || len(fixes) == 0 {
		return nil
	}
	fix, ok := fixes[0].(map[string]any)
	if !ok {
		return nil
	}
	var edits []any
	if changes, ok := mapSlice(fix, "artifactChanges"); ok {
		for _, changeRaw := range changes {
			change, ok := changeRaw.(map[string]any)
			if !ok {
				continue
			}
			uri := sarifArtifactURI(change)
			if uri == "" {
				continue
			}
			replacements, ok := mapSlice(change, "replacements")
			if !ok {
				continue
			}
			for _, replacementRaw := range replacements {
				replacement, ok := replacementRaw.(map[string]any)
				if !ok {
					continue
				}
				rng := mapRegion(replacement["deletedRegion"])
				if rng == nil {
					continue
				}
				edit := map[string]any{
					"location": map[string]any{
						"artifact": uri,
						"range":    rng,
					},
				}
				if inserted, ok := mapMap(replacement, "insertedContent"); ok {
					if text, ok := inserted["text"].(string); ok && text != "" {
						edit["replacement"] = text
					}
				}
				edits = append(edits, edit)
			}
		}
	}
	if len(edits) == 0 {
		return nil
	}
	mapped := map[string]any{
		"applicability": "unsafe",
		"edits":         edits,
	}
	if rationale, ok := messageText(fix["description"]); ok {
		mapped["rationale"] = rationale
	}
	return mapped
}

// mapRelated maps a result's relatedLocations entries that carry a message
// and/or a physical location.
func mapRelated(result map[string]any, code string) []any {
	var mapped []any
	related, ok := mapSlice(result, "relatedLocations")
	if !ok {
		return mapped
	}
	for _, itemRaw := range related {
		item, ok := itemRaw.(map[string]any)
		if !ok {
			continue
		}
		message, hasMessage := messageText(item["message"])
		location := mapLocation(item["physicalLocation"])
		if !hasMessage && location == nil {
			continue
		}
		entry := map[string]any{"code": code}
		if hasMessage {
			entry["message"] = message
		}
		if location != nil {
			entry["location"] = location
		}
		mapped = append(mapped, entry)
	}
	return mapped
}

// mapRun maps one SARIF run's results to Precono diagnostics.
func mapRun(runRaw any) []any {
	var diagnostics []any
	run, ok := runRaw.(map[string]any)
	if !ok {
		return diagnostics
	}
	var driver map[string]any
	if tool, ok := mapMap(run, "tool"); ok {
		driver, _ = mapMap(tool, "driver")
	}
	name := ""
	if driver != nil {
		name, _ = mapString(driver, "name")
	}
	if name == "" {
		name = "sarif"
	}
	source := normalizeIdentifier(name, true)
	var rules []any
	if driver != nil {
		rules, _ = mapSlice(driver, "rules")
	}
	results, ok := mapSlice(run, "results")
	if !ok {
		return diagnostics
	}
	for _, resultRaw := range results {
		result, ok := resultRaw.(map[string]any)
		if !ok {
			continue
		}
		kind := "fail"
		if s, ok := result["kind"].(string); ok {
			kind = s
		}
		if kind == "pass" || kind == "notApplicable" {
			continue
		}
		rawRuleID := ""
		var rule map[string]any
		if ruleID, ok := result["ruleId"].(string); ok && ruleID != "" {
			rawRuleID = ruleID
			for _, ruleRaw := range rules {
				candidate, ok := ruleRaw.(map[string]any)
				if !ok {
					continue
				}
				if id, _ := candidate["id"].(string); id == ruleID {
					rule = candidate
					break
				}
			}
		}
		if rule == nil {
			if index, ok := intValue(result["ruleIndex"]); ok && index >= 0 && index < len(rules) {
				rule, _ = rules[index].(map[string]any)
				if rawRuleID == "" && rule != nil {
					if id, ok := rule["id"].(string); ok && id != "" {
						rawRuleID = id
					}
				}
			}
		}
		raw := rawRuleID
		if raw == "" {
			raw = "SARIF_UNKNOWN"
		}
		code := normalizeIdentifier(raw, false)
		level := ""
		hasLevel := false
		if s, ok := result["level"].(string); ok {
			level = s
			hasLevel = true
		}
		if !hasLevel && rule != nil {
			if configuration, ok := mapMap(rule, "defaultConfiguration"); ok {
				if s, ok := configuration["level"].(string); ok {
					level = s
					hasLevel = true
				}
			}
		}
		if !hasLevel {
			level = "warning"
		}
		severity := levelToSeverity(level)
		message, hasMessage := messageText(result["message"])
		if !hasMessage && rule != nil {
			message, hasMessage = messageText(rule["shortDescription"])
		}
		if !hasMessage {
			message = code
		}
		diagnostic := map[string]any{
			"code":     code,
			"severity": severity,
			"message":  message,
			"source":   source,
		}
		if suppressions, ok := mapSlice(result, "suppressions"); ok && len(suppressions) > 0 {
			diagnostic["status"] = "suppressed"
		}
		if locations, ok := mapSlice(result, "locations"); ok && len(locations) > 0 {
			if first, ok := locations[0].(map[string]any); ok {
				if location := mapLocation(first["physicalLocation"]); location != nil {
					diagnostic["location"] = location
				}
			}
		}
		if related := mapRelated(result, code); len(related) > 0 {
			diagnostic["related"] = related
		}
		if fix := mapFix(result); fix != nil {
			diagnostic["fix"] = fix
		}
		if raw != code {
			diagnostic["metadata"] = map[string]any{"sarif_rule_id": raw}
		}
		diagnostics = append(diagnostics, diagnostic)
	}
	return diagnostics
}
