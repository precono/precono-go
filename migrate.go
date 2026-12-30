package precono

import "regexp"

var (
	legacyVersionRe = regexp.MustCompile(`^0\.[12]\.[0-9]+$`)

	legacyLocationKeys = []string{"document", "element_id", "line", "column", "span"}

	locationMigrationKeys = keySet(
		"artifact", "range", "pointer", "pointer_scheme", "symbol", "context",
		"document", "element_id", "line", "column", "span",
		"@context", "@type", "@id", "unmapped",
	)
)

func isLegacyLocationKey(key string) bool {
	for _, legacy := range legacyLocationKeys {
		if key == legacy {
			return true
		}
	}
	return false
}

// Migrate returns a deep-copied document migrated to the 0.3.0 wire shape:
// legacy 0.1/0.2 schema_version values are bumped to 0.3.0 and legacy Location
// fields (document, element_id, line, column, span) are rewritten into
// artifact/pointer/range.
func Migrate(document any) any {
	return migrateValue(document, false, true)
}

func migrateValue(value any, location, root bool) any {
	switch v := value.(type) {
	case map[string]any:
		working := v
		if location || (root && isRootLocation(v)) {
			working = migrateLocation(v)
		}
		out := make(map[string]any, len(working))
		for key, item := range working {
			if key == "schema_version" {
				if s, ok := item.(string); ok && legacyVersionRe.MatchString(s) {
					item = SchemaVersion
				}
			}
			childIsLocation := key == "location"
			out[key] = migrateValue(item, childIsLocation, false)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = migrateValue(item, false, false)
		}
		return out
	default:
		return v
	}
}

func isRootLocation(hash map[string]any) bool {
	hasLegacy := false
	for _, key := range legacyLocationKeys {
		if _, present := hash[key]; present {
			hasLegacy = true
			break
		}
	}
	if !hasLegacy {
		return false
	}
	for key := range hash {
		if locationMigrationKeys[key] {
			continue
		}
		if extensionKeyRe.MatchString(key) {
			continue
		}
		return false
	}
	return true
}

// legacyRange maps a legacy span or line/column pair onto a 0.3.0 range. A
// valid integer span wins; otherwise present integer line/column coordinates
// are used.
func legacyRange(location map[string]any) map[string]any {
	if spanRaw, present := location["span"]; present {
		if span, ok := spanRaw.(map[string]any); ok {
			start, hasStart := span["start"]
			end, hasEnd := span["end"]
			if hasStart && hasEnd && isIntegerValue(start) && isIntegerValue(end) {
				return map[string]any{
					"start": map[string]any{"offset": start},
					"end":   map[string]any{"offset": end},
				}
			}
		}
	}
	position := map[string]any{}
	if line, present := location["line"]; present && isIntegerValue(line) {
		position["line"] = line
	}
	if column, present := location["column"]; present && isIntegerValue(column) {
		position["column"] = column
	}
	if len(position) > 0 {
		return map[string]any{
			"start": copyMap(position),
			"end":   copyMap(position),
		}
	}
	return nil
}

func migrateLocation(location map[string]any) map[string]any {
	out := make(map[string]any, len(location))
	for key, value := range location {
		if isLegacyLocationKey(key) {
			continue
		}
		out[key] = value
	}
	if document, present := location["document"]; present {
		if _, hasArtifact := location["artifact"]; !hasArtifact {
			out["artifact"] = document
		}
	}
	if elementID, present := location["element_id"]; present {
		if _, hasPointer := location["pointer"]; !hasPointer {
			out["pointer"] = elementID
			out["pointer_scheme"] = "element-id"
		}
	}
	if _, hasRange := location["range"]; !hasRange {
		if rng := legacyRange(location); rng != nil {
			out["range"] = rng
		}
	}
	return out
}
