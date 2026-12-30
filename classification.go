package precono

import (
	"fmt"
	"sort"
)

// Redacted is the placeholder written in place of classified values.
const Redacted = "[redacted]"

// ClassificationRank returns the restrictiveness rank of a classification
// label (public = 0, internal = 1, private = 2, secret = 3). An empty label is
// treated as public (rank 0).
func ClassificationRank(label string) (int, error) {
	if label == "" {
		return 0, nil
	}
	for index, candidate := range Classifications {
		if candidate == label {
			return index, nil
		}
	}
	return 0, fmt.Errorf("unknown classification label: %q", label)
}

func classificationLabelRank(label any) (int, bool) {
	s, ok := label.(string)
	if !ok || s == "" {
		return 0, false
	}
	rank, err := ClassificationRank(s)
	if err != nil {
		return 0, false
	}
	return rank, true
}

// MostRestrictiveClassification returns the most restrictive of the given
// labels, ignoring empty labels. It returns "" when no label is given.
func MostRestrictiveClassification(labels ...string) (string, error) {
	best := ""
	bestRank := -1
	for _, label := range labels {
		if label == "" {
			continue
		}
		rank, err := ClassificationRank(label)
		if err != nil {
			return "", err
		}
		if rank > bestRank {
			best = label
			bestRank = rank
		}
	}
	return best, nil
}

// ResolveClassification is an alias of MostRestrictiveClassification.
var ResolveClassification = MostRestrictiveClassification

func profileList(profiles []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(profiles))
	for _, profile := range profiles {
		if profile != nil {
			out = append(out, profile)
		}
	}
	return out
}

func extensionClassifications(profiles []map[string]any) map[string]string {
	labels := map[string]string{}
	for _, profile := range profileList(profiles) {
		extensions, ok := profile["extensions"].(map[string]any)
		if !ok {
			continue
		}
		for key, declaration := range extensions {
			declMap, ok := declaration.(map[string]any)
			if !ok {
				continue
			}
			if label, ok := declMap["classification"].(string); ok && label != "" {
				labels[key] = label
			}
		}
	}
	return labels
}

func channelClassifications(profiles []map[string]any) map[string]string {
	labels := map[string]string{}
	for _, profile := range profileList(profiles) {
		channels, ok := profile["channels"].([]any)
		if !ok {
			continue
		}
		for _, raw := range channels {
			channel, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			name, ok := channel["name"].(string)
			if !ok {
				continue
			}
			if label, ok := channel["classification"].(string); ok && label != "" {
				labels[name] = label
			}
		}
	}
	return labels
}

// EffectiveClassification resolves the most restrictive classification label in
// scope for a message: its own classification, the declared classification of
// extension attributes present in metadata/attributes/location, and the
// classification of the channel it is emitted on. It defaults to "public".
func EffectiveClassification(message any, profiles ...map[string]any) (string, error) {
	data, err := messageMap(message)
	if err != nil {
		return "", err
	}
	labels := []string{}
	if classification, ok := mapString(data, "classification"); ok {
		labels = append(labels, classification)
	}
	extensions := extensionClassifications(profiles)
	for _, container := range []string{"metadata", "attributes"} {
		values, ok := mapMap(data, container)
		if !ok {
			continue
		}
		for key := range values {
			if label, declared := extensions[key]; declared {
				labels = append(labels, label)
			}
		}
	}
	if location, ok := mapMap(data, "location"); ok {
		for key := range location {
			if label, declared := extensions[key]; declared {
				labels = append(labels, label)
			}
		}
	}
	if channel, ok := mapString(data, "channel"); ok {
		if label, declared := channelClassifications(profiles)[channel]; declared {
			labels = append(labels, label)
		}
	}
	resolved, err := MostRestrictiveClassification(labels...)
	if err != nil {
		return "", err
	}
	if resolved == "" {
		return "public", nil
	}
	return resolved, nil
}

// RedactValue replaces value with "[redacted]" when its classification label
// is more restrictive than maxLabel.
func RedactValue(value any, classification, maxLabel string) (any, error) {
	if classification == "" {
		return value, nil
	}
	rank, err := ClassificationRank(classification)
	if err != nil {
		return nil, err
	}
	maxRank, err := ClassificationRank(maxLabel)
	if err != nil {
		return nil, err
	}
	if rank > maxRank {
		return Redacted, nil
	}
	return value, nil
}

// RedactFields copies a record, redacting top-level fields whose label is more
// restrictive than maxLabel.
func RedactFields(record map[string]any, fieldLabels map[string]string, maxLabel string) (map[string]any, error) {
	out := copyMap(record)
	for _, key := range sortedStringKeys(fieldLabels) {
		if _, present := out[key]; !present {
			continue
		}
		value, err := RedactValue(out[key], fieldLabels[key], maxLabel)
		if err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, nil
}

func sortedStringKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

var locationContentKeys = keySet(
	"artifact", "range", "pointer", "pointer_scheme", "symbol", "context",
	"@context", "@type", "@id", "unmapped",
)

func redactCoreContent(record map[string]any) {
	if _, ok := record["message"].(string); ok {
		record["message"] = Redacted
	}
	if notes, ok := record["notes"].([]any); ok {
		redacted := make([]any, len(notes))
		for i := range notes {
			redacted[i] = Redacted
		}
		record["notes"] = redacted
	}
	for _, container := range []string{"metadata", "attributes"} {
		if values, ok := record[container].(map[string]any); ok {
			redacted := make(map[string]any, len(values))
			for key := range values {
				redacted[key] = Redacted
			}
			record[container] = redacted
		}
	}
	if _, ok := record["description"].(string); ok {
		record["description"] = Redacted
	}
	if location, ok := record["location"].(map[string]any); ok {
		if _, ok := location["context"].(string); ok {
			location["context"] = Redacted
		}
		for _, key := range sortedKeys(location) {
			if !locationContentKeys[key] {
				location[key] = Redacted
			}
		}
	}
	if fix, ok := record["fix"].(map[string]any); ok {
		if _, ok := fix["rationale"].(string); ok {
			fix["rationale"] = Redacted
		}
		if edits, ok := fix["edits"].([]any); ok {
			for _, raw := range edits {
				edit, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				if _, ok := edit["replacement"].(string); ok {
					edit["replacement"] = Redacted
				}
			}
		}
	}
}

func redactData(record map[string]any, maxLabel string, profiles []map[string]any) (map[string]any, error) {
	maxRank, err := ClassificationRank(maxLabel)
	if err != nil {
		return nil, err
	}
	if diagnostics, ok := record["diagnostics"].([]any); ok {
		for index, raw := range diagnostics {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			redacted, err := redactData(item, maxLabel, profiles)
			if err != nil {
				return nil, err
			}
			diagnostics[index] = redacted
		}
		return record, nil
	}
	extensions := extensionClassifications(profiles)
	if own, ok := mapString(record, "classification"); ok {
		ownRank, err := ClassificationRank(own)
		if err != nil {
			return nil, err
		}
		if ownRank > maxRank {
			redactCoreContent(record)
		}
	}
	for _, container := range []string{"metadata", "attributes"} {
		values, ok := record[container].(map[string]any)
		if !ok {
			continue
		}
		for _, key := range sortedKeys(values) {
			label, declared := extensions[key]
			if !declared {
				continue
			}
			rank, err := ClassificationRank(label)
			if err != nil {
				return nil, err
			}
			if rank > maxRank {
				values[key] = Redacted
			}
		}
	}
	if location, ok := record["location"].(map[string]any); ok {
		for _, key := range sortedKeys(location) {
			label, declared := extensions[key]
			if !declared {
				continue
			}
			rank, err := ClassificationRank(label)
			if err != nil {
				return nil, err
			}
			if rank > maxRank {
				location[key] = Redacted
			}
		}
	}
	return record, nil
}

// RedactMessage returns a copy of a message with payload values classified
// above maxLabel replaced with "[redacted]". Models are returned as new model
// instances; mappings are returned as new maps.
func RedactMessage(message any, maxLabel string, profiles ...map[string]any) (any, error) {
	if _, err := ClassificationRank(maxLabel); err != nil {
		return nil, err
	}
	switch v := message.(type) {
	case *Diagnostics:
		if v == nil {
			return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
		}
		redacted := make([]*Diagnostic, 0, len(v.Diagnostics))
		for _, item := range v.Diagnostics {
			next, err := redactDiagnostic(*item, maxLabel, profiles)
			if err != nil {
				return nil, err
			}
			redacted = append(redacted, next)
		}
		collection := *v
		collection.Diagnostics = redacted
		return &collection, nil
	case Diagnostics:
		return RedactMessage(&v, maxLabel, profiles...)
	case *Diagnostic:
		if v == nil {
			return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
		}
		return redactDiagnostic(*v, maxLabel, profiles)
	case Diagnostic:
		return redactDiagnostic(v, maxLabel, profiles)
	case *Channel:
		if v == nil {
			return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
		}
		return redactChannel(*v, maxLabel, profiles)
	case Channel:
		return redactChannel(v, maxLabel, profiles)
	case *LogEvent:
		if v == nil {
			return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
		}
		return redactLogEvent(*v, maxLabel, profiles)
	case LogEvent:
		return redactLogEvent(v, maxLabel, profiles)
	case map[string]any:
		return redactData(copyMap(v), maxLabel, profiles)
	default:
		if carrier, ok := message.(mapCarrier); ok {
			return redactData(copyMap(carrier.ToMap()), maxLabel, profiles)
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
}

func redactDiagnostic(diagnostic Diagnostic, maxLabel string, profiles []map[string]any) (*Diagnostic, error) {
	data, err := redactData(copyMap(diagnostic.ToMap()), maxLabel, profiles)
	if err != nil {
		return nil, err
	}
	return DiagnosticFromMap(data)
}

func redactChannel(channel Channel, maxLabel string, profiles []map[string]any) (*Channel, error) {
	data, err := redactData(copyMap(channel.ToMap()), maxLabel, profiles)
	if err != nil {
		return nil, err
	}
	return ChannelFromMap(data)
}

func redactLogEvent(event LogEvent, maxLabel string, profiles []map[string]any) (*LogEvent, error) {
	data, err := redactData(copyMap(event.ToMap()), maxLabel, profiles)
	if err != nil {
		return nil, err
	}
	return LogEventFromMap(data)
}

// RestrictForSink redacts a message to the maximum classification label a sink
// accepts.
func RestrictForSink(message any, maxLabel string, profiles ...map[string]any) (any, error) {
	return RedactMessage(message, maxLabel, profiles...)
}

// RestrictSinks filters sinks to those whose classification limit permits the
// message. Sinks without a limit use defaultMax (or "public" when empty).
func RestrictSinks(sinks []string, message any, sinkLimits map[string]string, defaultMax string, profiles ...map[string]any) ([]string, error) {
	effective, err := EffectiveClassification(message, profiles...)
	if err != nil {
		return nil, err
	}
	effectiveRank, err := ClassificationRank(effective)
	if err != nil {
		return nil, err
	}
	if defaultMax == "" {
		defaultMax = "public"
	}
	defaultRank, err := ClassificationRank(defaultMax)
	if err != nil {
		return nil, err
	}
	allowed := []string{}
	for _, sink := range sinks {
		rank := defaultRank
		if limit, ok := sinkLimits[sink]; ok {
			rank, err = ClassificationRank(limit)
			if err != nil {
				return nil, err
			}
		}
		if effectiveRank <= rank {
			allowed = append(allowed, sink)
		}
	}
	return allowed, nil
}

// SinkPolicy restricts messages to a maximum classification label.
type SinkPolicy struct {
	MaxClassification string
}

// Allows reports whether the sink may receive the message.
func (p SinkPolicy) Allows(message any, profiles ...map[string]any) (bool, error) {
	effective, err := EffectiveClassification(message, profiles...)
	if err != nil {
		return false, err
	}
	effectiveRank, err := ClassificationRank(effective)
	if err != nil {
		return false, err
	}
	maxRank, err := ClassificationRank(p.MaxClassification)
	if err != nil {
		return false, err
	}
	return effectiveRank <= maxRank, nil
}

// Restrict redacts the message to the sink's maximum classification label.
func (p SinkPolicy) Restrict(message any, profiles ...map[string]any) (any, error) {
	return RestrictForSink(message, p.MaxClassification, profiles...)
}
