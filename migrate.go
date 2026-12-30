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
		source := make(map[string]any, len(v))
		for key, item := range v {
			source[key] = item
		}
		if location || (root && isRootLocation(source)) {
			source = migrateLocation(source)
		}
		out := make(map[string]any, len(source))
		for key, item := range source {
			if key == "schema_version" {
				if s, ok := item.(string); ok && legacyVersionRe.MatchString(s) {
					item = SchemaVersion
				}
			}
			out[key] = migrateValue(item, key == "location", false)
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

func migrateLocation(location map[string]any) map[string]any {
	if document, present := location["document"]; present {
		if _, hasArtifact := location["artifact"]; !hasArtifact {
			location["artifact"] = document
		}
		delete(location, "document")
	}
	if elementID, present := location["element_id"]; present {
		if _, hasPointer := location["pointer"]; !hasPointer {
			location["pointer"] = elementID
			location["pointer_scheme"] = "element-id"
		}
		delete(location, "element_id")
	}
	migrateRange(location)
	for _, key := range legacyLocationKeys {
		delete(location, key)
	}
	return location
}

func migrateRange(location map[string]any) {
	if spanRaw, present := location["span"]; present {
		if span, ok := spanRaw.(map[string]any); ok {
			start, hasStart := span["start"]
			end, hasEnd := span["end"]
			if hasStart && hasEnd {
				location["range"] = map[string]any{
					"start": map[string]any{"offset": start},
					"end":   map[string]any{"offset": end},
				}
			}
		}
		return
	}
	_, hasLine := location["line"]
	_, hasColumn := location["column"]
	if !hasLine && !hasColumn {
		return
	}
	position := map[string]any{}
	if line, ok := intValue(location["line"]); ok {
		position["line"] = line
	}
	if column, ok := intValue(location["column"]); ok {
		position["column"] = column
	}
	if len(position) > 0 {
		location["range"] = map[string]any{
			"start": copyMap(position),
			"end":   copyMap(position),
		}
	}
}
