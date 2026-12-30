package precono

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
)

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func contentKeyFromMap(data map[string]any, inputDigest *string) (string, error) {
	identity := map[string]any{"code": data["code"]}
	if inputDigest != nil {
		identity["input_digest"] = *inputDigest
	}
	if location, present := data["location"]; present && location != nil {
		identity["location"] = location
	}
	text, err := CanonicalJSON(identity)
	if err != nil {
		return "", err
	}
	return sha256Hex(text), nil
}

// ContentKey returns the content-addressed identity of a diagnostic: the
// lowercase hex SHA-256 of the canonical JSON of an object holding its code,
// its location (when present) and the optional input_digest.
func ContentKey(diagnostic any, inputDigest ...string) (string, error) {
	data, err := diagnosticMap(diagnostic)
	if err != nil {
		return "", err
	}
	var digest *string
	if len(inputDigest) > 0 {
		d := inputDigest[0]
		digest = &d
	}
	return contentKeyFromMap(data, digest)
}

// FilterByArtifacts keeps the diagnostics whose location.artifact is in
// artifacts.
func FilterByArtifacts(diagnostics any, artifacts []string) ([]*Diagnostic, error) {
	items, err := asDiagnosticList(diagnostics)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, artifact := range artifacts {
		allowed[artifact] = true
	}
	kept := make([]*Diagnostic, 0)
	for _, item := range items {
		if item.Location != nil && item.Location.Artifact != nil && allowed[*item.Location.Artifact] {
			kept = append(kept, item)
		}
	}
	return kept, nil
}

// EscalateMultiplicity returns the diagnostics in input order with severity
// escalated one step per additional occurrence of the same content key, capped
// at "error".
func EscalateMultiplicity(diagnostics any, inputDigest ...string) ([]*Diagnostic, error) {
	items, err := asDiagnosticList(diagnostics)
	if err != nil {
		return nil, err
	}
	var digest *string
	if len(inputDigest) > 0 {
		d := inputDigest[0]
		digest = &d
	}
	severityOrder := []string{"hint", "info", "warning", "error"}
	severityIndex := func(severity string) int {
		for i, s := range severityOrder {
			if s == severity {
				return i
			}
		}
		return 0
	}
	keys := make([]string, len(items))
	counts := map[string]int{}
	for i, item := range items {
		key, err := contentKeyFromMap(item.ToMap(), digest)
		if err != nil {
			return nil, err
		}
		keys[i] = key
		counts[key]++
	}
	escalated := make([]*Diagnostic, len(items))
	for i, item := range items {
		steps := counts[keys[i]] - 1
		index := severityIndex(item.Severity)
		next := index + steps
		if next > len(severityOrder)-1 {
			next = len(severityOrder) - 1
		}
		if severityOrder[next] == item.Severity {
			escalated[i] = item
			continue
		}
		copyValue := *item
		copyValue.Severity = severityOrder[next]
		escalated[i] = &copyValue
	}
	return escalated, nil
}

// Baseline is a stored set of content keys with their run counts.
type Baseline struct {
	SchemaVersion string
	Keys          map[string]int
}

// BaselineFromMap builds a Baseline from a JSON-shaped map.
func BaselineFromMap(data map[string]any) (*Baseline, error) {
	keys := map[string]int{}
	if raw, present := data["keys"]; present && raw != nil {
		keysMap, ok := raw.(map[string]any)
		if !ok {
			return nil, ValidationErrors{{Pointer: "/keys", Keyword: "type"}}
		}
		for key, value := range keysMap {
			n, _ := intValue(value)
			keys[key] = n
		}
	}
	schemaVersion := SchemaVersion
	if v, ok := mapString(data, "schema_version"); ok {
		schemaVersion = v
	}
	return &Baseline{SchemaVersion: schemaVersion, Keys: keys}, nil
}

// ParseBaseline parses a JSON baseline document.
func ParseBaseline(data []byte) (*Baseline, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return BaselineFromMap(obj)
}

// ToMap converts the baseline to its JSON wire shape.
func (b Baseline) ToMap() map[string]any {
	schemaVersion := b.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	keys := map[string]any{}
	for key, count := range b.Keys {
		keys[key] = count
	}
	return map[string]any{
		"schema_version": schemaVersion,
		"keys":           keys,
	}
}

func (b *Baseline) runCounts(diagnostics any, inputDigest *string) (map[string]int, error) {
	items, err := asDiagnosticList(diagnostics)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, item := range items {
		key, err := contentKeyFromMap(item.ToMap(), inputDigest)
		if err != nil {
			return nil, err
		}
		counts[key]++
	}
	return counts, nil
}

// Diff compares a run of diagnostics against the baseline.
func (b *Baseline) Diff(diagnostics any, inputDigest ...string) (map[string]any, error) {
	var digest *string
	if len(inputDigest) > 0 {
		d := inputDigest[0]
		digest = &d
	}
	counts, err := b.runCounts(diagnostics, digest)
	if err != nil {
		return nil, err
	}
	newKeys := []string{}
	resolved := []string{}
	unchanged := []string{}
	for key := range counts {
		if _, ok := b.Keys[key]; ok {
			unchanged = append(unchanged, key)
		} else {
			newKeys = append(newKeys, key)
		}
	}
	for key := range b.Keys {
		if _, ok := counts[key]; !ok {
			resolved = append(resolved, key)
		}
	}
	sort.Strings(newKeys)
	sort.Strings(resolved)
	sort.Strings(unchanged)
	countsOut := map[string]any{}
	for key, count := range counts {
		countsOut[key] = count
	}
	return map[string]any{
		"new":       toAnySliceStrings(newKeys),
		"resolved":  toAnySliceStrings(resolved),
		"unchanged": toAnySliceStrings(unchanged),
		"counts":    countsOut,
	}, nil
}

// Update returns a new baseline whose keys are the run keys with their run
// counts (baseline keys absent from the run are dropped).
func (b *Baseline) Update(diagnostics any, inputDigest ...string) (*Baseline, error) {
	var digest *string
	if len(inputDigest) > 0 {
		d := inputDigest[0]
		digest = &d
	}
	counts, err := b.runCounts(diagnostics, digest)
	if err != nil {
		return nil, err
	}
	return &Baseline{SchemaVersion: SchemaVersion, Keys: counts}, nil
}

// Attestation builds an in-toto Statement attesting to a Diagnostics payload.
func Attestation(diagnostics any, tool map[string]any, inputDigest string) (map[string]any, error) {
	var model *Diagnostics
	switch v := diagnostics.(type) {
	case *Diagnostics:
		model = v
	case Diagnostics:
		model = &v
	case map[string]any:
		parsed, err := DiagnosticsFromMap(v)
		if err != nil {
			return nil, err
		}
		model = parsed
	default:
		items, err := asDiagnosticList(diagnostics)
		if err != nil {
			return nil, err
		}
		model = &Diagnostics{SchemaVersion: SchemaVersion, Diagnostics: items}
	}
	if model.SchemaVersion == "" {
		model.SchemaVersion = SchemaVersion
	}
	payloadText, err := CanonicalJSON(model.ToMap())
	if err != nil {
		return nil, err
	}
	keySet := make([]string, 0, len(model.Diagnostics))
	for _, item := range model.Diagnostics {
		key, err := ContentKey(item)
		if err != nil {
			return nil, err
		}
		keySet = append(keySet, key)
	}
	sort.Strings(keySet)
	return map[string]any{
		"_type": "https://in-toto.io/Statement/v1",
		"subject": []any{
			map[string]any{
				"name":   "precono-diagnostics",
				"digest": map[string]any{"sha256": sha256Hex(payloadText)},
			},
		},
		"predicateType": "https://precono.org/attestation/v1",
		"predicate": map[string]any{
			"tool":           copyMap(tool),
			"schema_version": SchemaVersion,
			"input_digest": map[string]any{
				"algorithm": "sha256",
				"value":     inputDigest,
			},
			"diagnostic_count": len(model.Diagnostics),
			"content_keys":     toAnySliceStrings(keySet),
		},
	}, nil
}
