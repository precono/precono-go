package precono

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	dateTimeRe     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?([Zz]|[+-][0-9]{2}:[0-9]{2})$`)
	extensionKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

	patternCache sync.Map // string -> *regexp.Regexp
)

type mapCarrier interface {
	ToMap() map[string]any
}

func coerceValue(v any) any {
	if m, ok := v.(mapCarrier); ok {
		return m.ToMap()
	}
	return v
}

func patternMatches(pattern, value string) bool {
	if cached, ok := patternCache.Load(pattern); ok {
		return cached.(*regexp.Regexp).MatchString(value)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	patternCache.Store(pattern, re)
	return re.MatchString(value)
}

// Validate validates a JSON-shaped value against the schema for target.
// Targets are diagnostic, location, channel, log_event, diagnostics,
// provenance, stream_envelope and policy. An unknown target yields a single
// error with keyword "unknown_target".
func Validate(target string, value any) []ValidationError {
	value = coerceValue(value)
	if target != "stream_envelope" && documentFor(target) == nil {
		return []ValidationError{{Pointer: "", Keyword: "unknown_target", Message: fmt.Sprintf("unknown Precono target: %q", target)}}
	}
	if payload, ok := nativeJSONPayload(value); ok {
		if errs, ok := nativeValidate(target, payload); ok {
			return errs
		}
	}
	if target == "stream_envelope" {
		return validateStreamEnvelope(value)
	}
	doc := documentFor(target)
	return validateNode(doc, value, "", doc)
}

func validateNode(schema any, value any, pointer string, root any) []ValidationError {
	if schema == nil {
		return nil
	}
	sm, ok := schema.(map[string]any)
	if !ok {
		return nil
	}
	if ref, ok := sm["$ref"].(string); ok {
		if strings.HasPrefix(ref, "#") {
			return validateNode(resolveFragment(root, ref), value, pointer, root)
		}
		referenced := resolveSchemaRef(ref)
		return validateNode(referenced, value, pointer, referenced)
	}

	var errors []ValidationError

	if typeSpec, hasType := sm["type"]; hasType {
		if !matchesTypeSpec(typeSpec, value) {
			return []ValidationError{{Pointer: pointer, Keyword: "type"}}
		}
	}

	if enumSpec, ok := sm["enum"].([]any); ok && !enumContains(enumSpec, value) {
		errors = append(errors, ValidationError{Pointer: pointer, Keyword: "enum"})
	}

	if obj, ok := value.(map[string]any); ok {
		errors = append(errors, validateObject(sm, obj, pointer, root)...)
	}

	if arr, ok := value.([]any); ok {
		if items, ok := sm["items"].(map[string]any); ok {
			for index, item := range arr {
				errors = append(errors, validateNode(items, item, pointerJoin(pointer, fmt.Sprintf("%d", index)), root)...)
			}
		}
	}

	if s, ok := value.(string); ok {
		if minLength, ok := asFloat(sm["minLength"]); ok {
			if float64(utf8.RuneCountInString(s)) < minLength {
				errors = append(errors, ValidationError{Pointer: pointer, Keyword: "minLength"})
			}
		}
		if pattern, ok := sm["pattern"].(string); ok {
			if !patternMatches(pattern, s) {
				errors = append(errors, ValidationError{Pointer: pointer, Keyword: "pattern"})
			}
		}
		if format, ok := sm["format"].(string); ok && format == "date-time" {
			if !dateTimeRe.MatchString(s) {
				errors = append(errors, ValidationError{Pointer: pointer, Keyword: "format"})
			}
		}
	}

	if f, ok := asFloat(value); ok {
		if minimum, ok := asFloat(sm["minimum"]); ok && f < minimum {
			errors = append(errors, ValidationError{Pointer: pointer, Keyword: "minimum"})
		}
		if maximum, ok := asFloat(sm["maximum"]); ok && f > maximum {
			errors = append(errors, ValidationError{Pointer: pointer, Keyword: "maximum"})
		}
	}

	return errors
}

func matchesTypeSpec(typeSpec any, value any) bool {
	switch t := typeSpec.(type) {
	case string:
		return isJSONType(t, value)
	case []any:
		for _, candidate := range t {
			if s, ok := candidate.(string); ok && isJSONType(s, value) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func enumContains(enumSpec []any, value any) bool {
	for _, candidate := range enumSpec {
		if jsonEqual(candidate, value) {
			return true
		}
	}
	return false
}

func validateObject(schema map[string]any, value map[string]any, pointer string, root any) []ValidationError {
	var errors []ValidationError

	if minProps, ok := asFloat(schema["minProperties"]); ok {
		if float64(len(value)) < minProps {
			errors = append(errors, ValidationError{Pointer: pointer, Keyword: "minProperties"})
		}
	}

	if required, ok := schema["required"].([]any); ok {
		for _, prop := range required {
			name, ok := prop.(string)
			if !ok {
				continue
			}
			if _, present := value[name]; !present {
				errors = append(errors, ValidationError{Pointer: pointerJoin(pointer, name), Keyword: "required"})
			}
		}
	}

	properties, _ := schema["properties"].(map[string]any)
	for _, prop := range sortedKeys(properties) {
		if item, present := value[prop]; present {
			errors = append(errors, validateNode(properties[prop], item, pointerJoin(pointer, prop), root)...)
		}
	}

	extra := schema["additionalProperties"]
	switch extraSpec := extra.(type) {
	case bool:
		if !extraSpec {
			for _, key := range sortedKeys(value) {
				if _, declared := properties[key]; declared {
					continue
				}
				errors = append(errors, ValidationError{Pointer: pointerJoin(pointer, key), Keyword: "additionalProperties"})
			}
		}
	case map[string]any:
		for _, key := range sortedKeys(value) {
			if _, declared := properties[key]; declared {
				continue
			}
			errors = append(errors, validateNode(extraSpec, value[key], pointerJoin(pointer, key), root)...)
		}
	}

	return errors
}

// profileNamespacedExtension matches "<profile>.<attribute>".
func profileNamespacedExtension(name, key string) bool {
	re, err := regexp.Compile(`^` + regexp.QuoteMeta(name) + `\.[a-z][a-z0-9_]*$`)
	if err != nil {
		return false
	}
	return re.MatchString(key)
}

func profileLint(profile map[string]any) []ValidationError {
	var errors []ValidationError
	name, _ := profile["profile"].(string)
	source, _ := profile["source"].(string)

	prefixes := []string{}
	if raw, ok := profile["code_prefixes"].([]any); ok {
		for _, p := range raw {
			if s, ok := p.(string); ok {
				prefixes = append(prefixes, s)
			}
		}
	}
	prefixes = append(prefixes, strings.ToUpper(source)+"_")

	if codes, ok := profile["codes"].(map[string]any); ok {
		for _, code := range sortedKeys(codes) {
			namespaced := false
			for _, prefix := range prefixes {
				if strings.HasPrefix(code, prefix) {
					namespaced = true
					break
				}
			}
			if !namespaced {
				errors = append(errors, ValidationError{Pointer: "/codes/" + code, Keyword: "namespace"})
			}
		}
	}

	if extensions, ok := profile["extensions"].(map[string]any); ok {
		for _, key := range sortedKeys(extensions) {
			if name == "" || !profileNamespacedExtension(name, key) {
				errors = append(errors, ValidationError{Pointer: "/extensions/" + key, Keyword: "namespace"})
			}
		}
	}

	if channels, ok := profile["channels"].([]any); ok {
		for index, raw := range channels {
			channel, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if channelName, ok := channel["name"].(string); ok {
				first := strings.Split(channelName, ".")[0]
				if first != source && first != name {
					errors = append(errors, ValidationError{Pointer: fmt.Sprintf("/channels/%d/name", index), Keyword: "namespace"})
				}
			}
			if rawSource, present := channel["source"]; present {
				channelSource, ok := rawSource.(string)
				if !ok || channelSource != source {
					errors = append(errors, ValidationError{Pointer: fmt.Sprintf("/channels/%d/source", index), Keyword: "const"})
				}
			}
		}
	}

	return errors
}

// ValidateProfile validates a profile fragment: the profile metaschema plus
// the namespace ownership lint rules.
func ValidateProfile(profile any) []ValidationError {
	coerced := coerceValue(profile)
	if payload, ok := nativeJSONPayload(coerced); ok {
		if errs, ok := nativeValidateProfile(payload); ok {
			return errs
		}
	}
	payload, ok := coerced.(map[string]any)
	if !ok {
		return []ValidationError{{Pointer: "", Keyword: "type"}}
	}
	errors := validateNode(documentFor("profile"), payload, "", documentFor("profile"))
	errors = append(errors, profileLint(payload)...)
	return errors
}

// ValidateWithRegistry validates a message against a list of registered
// profile fragments: schema validation plus profile/registry checks. In strict
// mode, diagnostic codes are also checked against the registered profile's
// code dictionary.
func ValidateWithRegistry(target string, value any, profiles []map[string]any, strict bool) []ValidationError {
	value = coerceValue(value)
	if target == "stream_envelope" || documentFor(target) != nil {
		if inputJSON, ok := nativeJSONPayload(value); ok {
			allNative := true
			for _, profile := range profiles {
				if !isJSONShaped(profile) {
					allNative = false
					break
				}
			}
			if allNative {
				if profilesJSON, err := json.Marshal(profiles); err == nil {
					if errs, ok := nativeValidateWithRegistry(target, inputJSON, string(profilesJSON), strict); ok {
						return errs
					}
				}
			}
		}
	}
	errors := Validate(target, value)
	errors = append(errors, registryErrors(target, value, profiles, strict)...)
	return errors
}

func registryErrors(target string, value any, profiles []map[string]any, strict bool) []ValidationError {
	var errors []ValidationError
	if target != "diagnostic" {
		return errors
	}
	payload, ok := value.(map[string]any)
	if !ok {
		return errors
	}

	bySource := map[string]map[string]any{}
	extensions := map[string]any{}
	for _, profile := range profiles {
		if profile == nil {
			continue
		}
		if source, ok := profile["source"].(string); ok {
			bySource[source] = profile
		}
		if declared, ok := profile["extensions"].(map[string]any); ok {
			for key, item := range declared {
				extensions[key] = item
			}
		}
	}

	source, _ := payload["source"].(string)
	profile, registered := bySource[source]
	if !registered {
		errors = append(errors, ValidationError{Pointer: "/source", Keyword: "unregistered_source"})
	} else {
		prefixes := []string{}
		if raw, ok := profile["code_prefixes"].([]any); ok {
			for _, p := range raw {
				if s, ok := p.(string); ok {
					prefixes = append(prefixes, s)
				}
			}
		}
		prefixes = append(prefixes, strings.ToUpper(source)+"_")
		if code, ok := payload["code"].(string); ok {
			namespaced := false
			for _, prefix := range prefixes {
				if strings.HasPrefix(code, prefix) {
					namespaced = true
					break
				}
			}
			if !namespaced {
				errors = append(errors, ValidationError{Pointer: "/code", Keyword: "namespace"})
			}
		}
		if strict {
			errors = append(errors, strictCodeErrors(payload, profile)...)
		}
	}

	if metadata, ok := payload["metadata"].(map[string]any); ok {
		errors = append(errors, extensionErrors(metadata, "/metadata", extensions)...)
	}
	if location, ok := payload["location"].(map[string]any); ok {
		errors = append(errors, extensionErrors(location, "/location", extensions)...)
	}

	return errors
}

func extensionErrors(fields map[string]any, pointer string, extensions map[string]any) []ValidationError {
	var errors []ValidationError
	for _, key := range sortedKeys(fields) {
		if !extensionKeyRe.MatchString(key) {
			continue
		}
		declaration, declared := extensions[key]
		if !declared {
			errors = append(errors, ValidationError{Pointer: pointerJoin(pointer, key), Keyword: "undeclared_extension"})
			continue
		}
		var declaredType string
		if declMap, ok := declaration.(map[string]any); ok {
			declaredType, _ = declMap["type"].(string)
		}
		if !isJSONType(declaredType, fields[key]) {
			errors = append(errors, ValidationError{Pointer: pointerJoin(pointer, key), Keyword: "type"})
		}
	}
	return errors
}

func strictCodeErrors(value map[string]any, profile map[string]any) []ValidationError {
	codes, ok := profile["codes"].(map[string]any)
	if !ok || len(codes) == 0 {
		return nil
	}
	resolved := map[string]any{}
	for key, entry := range codes {
		resolved[key] = entry
	}
	for _, entry := range codes {
		entryMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		aliases, ok := entryMap["aliases"].([]any)
		if !ok {
			continue
		}
		for _, alias := range aliases {
			aliasString, ok := alias.(string)
			if !ok {
				continue
			}
			if _, exists := resolved[aliasString]; !exists {
				resolved[aliasString] = entry
			}
		}
	}
	code, ok := value["code"].(string)
	if !ok {
		return nil
	}
	entry, found := resolved[code]
	if !found {
		return []ValidationError{{Pointer: "/code", Keyword: "unknown_code"}}
	}
	if entryMap, ok := entry.(map[string]any); ok {
		if deprecated, ok := entryMap["deprecated"].(bool); ok && deprecated {
			return []ValidationError{{Pointer: "/code", Keyword: "deprecated_code"}}
		}
	}
	return nil
}
