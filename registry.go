package precono

import (
	"crypto/sha256"
	"encoding/hex"
)

// Registry aggregates profile fragments declared by libraries.
type Registry struct {
	profiles []map[string]any
}

// NewRegistry builds a Registry from profile fragments.
func NewRegistry(profiles ...map[string]any) *Registry {
	cp := make([]map[string]any, 0, len(profiles))
	for _, profile := range profiles {
		cp = append(cp, profile)
	}
	return &Registry{profiles: cp}
}

// Profiles returns the registered profile fragments.
func (r *Registry) Profiles() []map[string]any {
	out := make([]map[string]any, len(r.profiles))
	copy(out, r.profiles)
	return out
}

// Validate validates a message against the registry's profiles.
func (r *Registry) Validate(target string, value any, strict bool) []ValidationError {
	return ValidateWithRegistry(target, value, r.profiles, strict)
}

// Sources lists the registered profile sources in order of first appearance.
func (r *Registry) Sources() []string {
	sources := []string{}
	seen := map[string]bool{}
	for _, profile := range r.profiles {
		if profile == nil {
			continue
		}
		if source, ok := profile["source"].(string); ok && !seen[source] {
			seen[source] = true
			sources = append(sources, source)
		}
	}
	return sources
}

// Codes returns the merged diagnostic-code dictionary entries.
func (r *Registry) Codes() map[string]any {
	codes := map[string]any{}
	for _, profile := range r.profiles {
		if profile == nil {
			continue
		}
		if entries, ok := profile["codes"].(map[string]any); ok {
			for key, entry := range entries {
				codes[key] = entry
			}
		}
	}
	return codes
}

// Extensions returns the merged extension declarations.
func (r *Registry) Extensions() map[string]any {
	extensions := map[string]any{}
	for _, profile := range r.profiles {
		if profile == nil {
			continue
		}
		if declared, ok := profile["extensions"].(map[string]any); ok {
			for key, entry := range declared {
				extensions[key] = entry
			}
		}
	}
	return extensions
}

// Channels returns the channels declared by all profiles in order.
func (r *Registry) Channels() []any {
	channels := []any{}
	for _, profile := range r.profiles {
		if profile == nil {
			continue
		}
		if declared, ok := profile["channels"].([]any); ok {
			channels = append(channels, declared...)
		}
	}
	return channels
}

// ResolveCode resolves a declared code or one of its aliases to its canonical
// entry key.
func (r *Registry) ResolveCode(code string) (string, bool) {
	codes := r.Codes()
	if _, ok := codes[code]; ok {
		return code, true
	}
	for _, key := range sortedKeys(codes) {
		entry, ok := codes[key].(map[string]any)
		if !ok {
			continue
		}
		aliases, ok := entry["aliases"].([]any)
		if !ok {
			continue
		}
		for _, alias := range aliases {
			if s, ok := alias.(string); ok && s == code {
				return key, true
			}
		}
	}
	return "", false
}

// DescribeProfile returns a discovery summary of a profile fragment.
func (r *Registry) DescribeProfile(profile map[string]any) map[string]any {
	return DescribeProfile(profile)
}

// DescribeProfile returns a discovery summary of a profile fragment:
// profile, profile_version, source, schema_version, sorted codes, channel
// names in declared order, sorted extensions and code_prefixes.
func DescribeProfile(profile map[string]any) map[string]any {
	codes := []string{}
	if entries, ok := profile["codes"].(map[string]any); ok {
		codes = sortedKeys(entries)
	}
	extensions := []string{}
	if entries, ok := profile["extensions"].(map[string]any); ok {
		extensions = sortedKeys(entries)
	}
	channels := []string{}
	if declared, ok := profile["channels"].([]any); ok {
		for _, raw := range declared {
			channel, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if name, ok := channel["name"].(string); ok {
				channels = append(channels, name)
			}
		}
	}
	prefixes := []any{}
	if raw, ok := profile["code_prefixes"].([]any); ok {
		prefixes = append(prefixes, raw...)
	}

	var profileVersion any = SchemaVersion
	if v, ok := profile["profile_version"]; ok {
		profileVersion = v
	}
	var schemaVersion any = SchemaVersion
	if v, ok := profile["schema_version"]; ok {
		schemaVersion = v
	}

	return map[string]any{
		"profile":         profile["profile"],
		"profile_version": profileVersion,
		"source":          profile["source"],
		"schema_version":  schemaVersion,
		"codes":           toAnySliceStrings(codes),
		"channels":        toAnySliceStrings(channels),
		"extensions":      toAnySliceStrings(extensions),
		"code_prefixes":   prefixes,
	}
}

func toAnySliceStrings(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// ProfileDigest is the lowercase hex SHA-256 of the canonical JSON of a
// profile object with the top-level "signature" member removed.
func ProfileDigest(profile map[string]any) (string, error) {
	unsigned := map[string]any{}
	for key, value := range profile {
		if key == "signature" {
			continue
		}
		unsigned[key] = value
	}
	text, err := CanonicalJSON(unsigned)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:]), nil
}
