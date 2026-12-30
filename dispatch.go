package precono

// DetectMessageTarget detects the Precono message target of a JSON-shaped
// message object, in precedence order: diagnostics, diagnostic, log_event,
// channel. It returns "" when no target matches.
func DetectMessageTarget(value any) string {
	m, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	if _, ok := m["diagnostics"]; ok {
		return "diagnostics"
	}
	if _, ok := m["severity"]; ok {
		return "diagnostic"
	}
	if _, ok := m["code"]; ok {
		return "diagnostic"
	}
	if _, ok := m["channel"]; ok {
		return "log_event"
	}
	if _, ok := m["timestamp"]; ok {
		return "log_event"
	}
	if _, ok := m["name"]; ok {
		return "channel"
	}
	_, hasLevel := m["level"]
	_, hasSource := m["source"]
	if hasLevel && hasSource {
		return "channel"
	}
	return ""
}

var (
	envelopeExcludedKeys = []string{"diagnostics", "code", "severity", "name", "level", "source"}
	policyDispatchKeys   = []string{"filter", "routing", "escalations", "suppressions", "sampling", "budget"}
)

// DetectDocumentTarget detects the Precono target of a document for the CLI:
// stream_envelope (a "message" object without message-target discriminator
// keys), else the message target, else provenance, else policy. It returns ""
// when the document target cannot be determined.
func DetectDocumentTarget(value any) string {
	m, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	if _, ok := m["message"].(map[string]any); ok {
		excluded := false
		for _, key := range envelopeExcludedKeys {
			if _, present := m[key]; present {
				excluded = true
				break
			}
		}
		if !excluded {
			return "stream_envelope"
		}
	}
	if target := DetectMessageTarget(m); target != "" {
		return target
	}
	if _, ok := m["tool"]; ok {
		return "provenance"
	}
	if _, ok := m["input_digest"]; ok {
		return "provenance"
	}
	for _, key := range policyDispatchKeys {
		if _, ok := m[key]; ok {
			return "policy"
		}
	}
	return ""
}

func validateStreamEnvelope(value any) []ValidationError {
	document := documentFor("stream_envelope")
	errors := validateNode(document, value, "", document)
	m, ok := value.(map[string]any)
	if !ok {
		return errors
	}
	message, present := m["message"]
	if !present {
		return errors
	}
	messageMap, isMap := message.(map[string]any)
	if !isMap {
		found := false
		for _, err := range errors {
			if err.Pointer == "/message" && err.Keyword == "type" {
				found = true
				break
			}
		}
		if !found {
			errors = append(errors, ValidationError{Pointer: "/message", Keyword: "type"})
		}
		return errors
	}
	target := DetectMessageTarget(messageMap)
	if target == "" {
		errors = append(errors, ValidationError{Pointer: "/message", Keyword: "type"})
		return errors
	}
	for _, err := range Validate(target, messageMap) {
		errors = append(errors, ValidationError{
			Pointer: "/message" + err.Pointer,
			Keyword: err.Keyword,
			Message: err.Message,
		})
	}
	return errors
}
