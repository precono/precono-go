package precono

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// The schema files and manifest are embedded from the precono-schema submodule.
//
//go:embed precono-schema/schema/*.json precono-schema/manifest.json
var schemaFS embed.FS

// schemaFiles maps a validation target to its embedded schema file name.
var schemaFiles = map[string]string{
	"diagnostic":      "diagnostic.schema.json",
	"location":        "location.schema.json",
	"channel":         "channel.schema.json",
	"log_event":       "log_event.schema.json",
	"diagnostics":     "diagnostics.schema.json",
	"profile":         "profile.schema.json",
	"provenance":      "provenance.schema.json",
	"stream_envelope": "stream_envelope.schema.json",
	"policy":          "policy.schema.json",
}

// schemaTargetOrder is the order used by "precono schema" to list targets; it
// matches the order of the manifest's "schemas" object.
var schemaTargetOrder = []string{
	"diagnostic",
	"location",
	"channel",
	"log_event",
	"diagnostics",
	"profile",
	"dictionary",
	"provenance",
	"stream_envelope",
	"policy",
}

type schemaManifest struct {
	SchemaVersion string            `json:"schema_version"`
	Schemas       map[string]string `json:"schemas"`
	Vocabulary    map[string]string `json:"vocabulary"`
}

var (
	schemaOnce     sync.Once
	schemaDocs     map[string]map[string]any
	schemaDocNames map[string]map[string]any // file name -> document
	manifestDoc    schemaManifest
	schemaEnums    map[string][]string
	schemaInitErr  error
)

func loadSchemas() {
	schemaOnce.Do(func() {
		schemaDocs = map[string]map[string]any{}
		schemaDocNames = map[string]map[string]any{}
		for target, filename := range schemaFiles {
			data, err := schemaFS.ReadFile("precono-schema/schema/" + filename)
			if err != nil {
				schemaInitErr = fmt.Errorf("precono: read embedded schema %s: %w", filename, err)
				return
			}
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				schemaInitErr = fmt.Errorf("precono: parse embedded schema %s: %w", filename, err)
				return
			}
			schemaDocs[target] = doc
			schemaDocNames[filename] = doc
		}
		manifestData, err := schemaFS.ReadFile("precono-schema/manifest.json")
		if err != nil {
			schemaInitErr = fmt.Errorf("precono: read embedded manifest: %w", err)
			return
		}
		if err := json.Unmarshal(manifestData, &manifestDoc); err != nil {
			schemaInitErr = fmt.Errorf("precono: parse embedded manifest: %w", err)
			return
		}
		enumData, err := schemaFS.ReadFile("precono-schema/schema/enums.json")
		if err != nil {
			schemaInitErr = fmt.Errorf("precono: read embedded enums: %w", err)
			return
		}
		var enumDoc struct {
			Enums map[string]struct {
				Values []string `json:"values"`
			} `json:"enums"`
		}
		if err := json.Unmarshal(enumData, &enumDoc); err != nil {
			schemaInitErr = fmt.Errorf("precono: parse embedded enums: %w", err)
			return
		}
		schemaEnums = map[string][]string{}
		for name, entry := range enumDoc.Enums {
			schemaEnums[name] = entry.Values
		}
	})
	if schemaInitErr != nil {
		panic(schemaInitErr)
	}
}

func mustSchema() {
	loadSchemas()
}

// documentFor returns the schema document for a validation target.
func documentFor(target string) map[string]any {
	mustSchema()
	doc, ok := schemaDocs[target]
	if !ok {
		return nil
	}
	return doc
}

// resolveSchemaRef resolves a file $ref such as "location.schema.json".
func resolveSchemaRef(ref string) map[string]any {
	mustSchema()
	doc, ok := schemaDocNames[ref]
	if !ok {
		panic(fmt.Sprintf("precono: unknown schema reference %q", ref))
	}
	return doc
}

// enumValues returns the values of a shared enum vocabulary.
func enumValues(name string) []string {
	mustSchema()
	values := schemaEnums[name]
	out := make([]string, len(values))
	copy(out, values)
	return out
}

// schemaTargetNames lists the names accepted by "precono schema NAME".
func schemaTargetNames() []string {
	mustSchema()
	names := make([]string, 0, len(schemaTargetOrder)+3)
	seen := map[string]bool{}
	for _, name := range schemaTargetOrder {
		if _, ok := manifestDoc.Schemas[name]; ok {
			names = append(names, name)
			seen[name] = true
		}
	}
	// Include any manifest schema not covered by the ordered list.
	var extra []string
	for name := range manifestDoc.Schemas {
		if !seen[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	names = append(names, extra...)
	for _, name := range []string{"enums", "dictionary_data", "manifest"} {
		if !seen[name] {
			names = append(names, name)
			seen[name] = true
		}
	}
	return names
}

// schemaTargetText returns the raw text of an embedded schema target.
func schemaTargetText(name string) (string, bool) {
	mustSchema()
	var path string
	switch name {
	case "manifest":
		path = "precono-schema/manifest.json"
	case "enums":
		rel := manifestDoc.Vocabulary["enums"]
		if rel == "" {
			rel = "schema/enums.json"
		}
		path = "precono-schema/" + rel
	case "dictionary_data":
		rel := manifestDoc.Vocabulary["dictionary"]
		if rel == "" {
			rel = "schema/dictionary.json"
		}
		path = "precono-schema/" + rel
	default:
		rel, ok := manifestDoc.Schemas[name]
		if !ok {
			return "", false
		}
		path = "precono-schema/" + rel
	}
	data, err := schemaFS.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// pointerJoin appends a path segment to a JSON Pointer, matching the
// cross-runtime contract (segments are joined verbatim).
func pointerJoin(pointer, segment string) string {
	return pointer + "/" + segment
}

// resolveFragment resolves a JSON Pointer fragment ("#/$defs/name") against a
// root schema document.
func resolveFragment(root any, ref string) any {
	node := root
	rest := strings.TrimPrefix(ref, "#")
	for _, token := range strings.Split(rest, "/") {
		if token == "" {
			continue
		}
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		m, ok := node.(map[string]any)
		if !ok {
			return nil
		}
		next, ok := m[token]
		if !ok {
			return nil
		}
		node = next
	}
	return node
}

// SchemaTargetNames lists the schema target names accepted by the CLI
// "precono schema NAME" command, in manifest order (schemas, then enums,
// dictionary_data and manifest).
func SchemaTargetNames() []string {
	return schemaTargetNames()
}

// SchemaTargetText returns the raw text of an embedded schema document by
// target name.
func SchemaTargetText(name string) (string, bool) {
	return schemaTargetText(name)
}
