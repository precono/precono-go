package precono

import (
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestValidationErrorsTypeAndMessage(t *testing.T) {
	_, err := DiagnosticFromMap(map[string]any{"severity": "error"})
	var validationErrs ValidationErrors
	if !errors.As(err, &validationErrs) {
		t.Fatalf("expected ValidationErrors, got %T (%v)", err, err)
	}
	if !validationErrs.Has("/code", "required") || !validationErrs.Has("/message", "required") || !validationErrs.Has("/source", "required") {
		t.Fatalf("missing required errors: %v", validationErrs)
	}
	if !strings.HasPrefix(err.Error(), "precono validation failed: /code [required]") {
		t.Fatalf("unexpected error message: %q", err.Error())
	}
}

func TestValidateUnknownTarget(t *testing.T) {
	errs := Validate("bogus", map[string]any{})
	if len(errs) != 1 || errs[0].Keyword != "unknown_target" {
		t.Fatalf("unknown target errors = %v", errs)
	}
}

func TestValidateAcceptsModels(t *testing.T) {
	diagnostic, err := DiagnosticFromMap(map[string]any{
		"code": "ACME_PARSE_ERROR", "severity": "error", "message": "m", "source": "acme",
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if errs := Validate("diagnostic", diagnostic); len(errs) != 0 {
		t.Fatalf("model validation = %v", errs)
	}
	if errs := Validate("diagnostic", *diagnostic); len(errs) != 0 {
		t.Fatalf("value model validation = %v", errs)
	}
}

func TestCanonicalJSONRejectsInvalidValues(t *testing.T) {
	if _, err := CanonicalJSON(math.NaN()); err == nil {
		t.Fatalf("expected an error for NaN")
	}
	if _, err := CanonicalJSON(math.Inf(1)); err == nil {
		t.Fatalf("expected an error for Infinity")
	}
	if _, err := CanonicalJSON(make(chan int)); err == nil {
		t.Fatalf("expected an error for an unsupported value")
	}
}

func TestCanonicalJSONGoValues(t *testing.T) {
	got, err := CanonicalJSON(map[string]any{
		"b": []string{"x", "y"},
		"a": map[string]int{"z": 1},
		"c": 1,
	})
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	want := `{"a":{"z":1},"b":["x","y"],"c":1}`
	if got != want {
		t.Fatalf("canonical Go values = %s, want %s", got, want)
	}
}

func TestCanonicalJSONUTF16KeyOrder(t *testing.T) {
	got, err := CanonicalJSON(map[string]any{"＀": 1, "𝄞": 2, "a": 3})
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	if got != `{"a":3,"𝄞":2,"＀":1}` {
		t.Fatalf("UTF-16 key order = %s", got)
	}
}

func TestEncodeStreamDefaultTimestamp(t *testing.T) {
	message := map[string]any{
		"code": "ACME_PARSE_ERROR", "severity": "error", "message": "m", "source": "acme",
	}
	text, err := EncodeStream([]any{message})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected one line, got %d", len(lines))
	}
	envelope := DecodeStreamText(t, lines[0])
	timestamp, _ := mapString(envelope, "timestamp")
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`).MatchString(timestamp) {
		t.Fatalf("default timestamp = %q", timestamp)
	}
	messageMap := envelope["message"].(map[string]any)
	if messageMap["schema_version"] != SchemaVersion {
		t.Fatalf("message schema_version = %v", messageMap["schema_version"])
	}
}

func DecodeStreamText(t *testing.T, line string) map[string]any {
	t.Helper()
	envelopes, err := DecodeStream(line)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return envelopes[0].ToMap()
}

func TestDecodeStreamInvalidLine(t *testing.T) {
	if _, err := DecodeStream("{\"message\":\"not an object\"}\n"); err == nil {
		t.Fatalf("expected a validation error for an invalid stream line")
	}
}

func TestRegistryResolveCodeAlias(t *testing.T) {
	registry := NewRegistry(map[string]any{
		"source": "lifecycle",
		"codes": map[string]any{
			"LIFECYCLE_NEW": map[string]any{
				"source": "lifecycle", "summary": "Current code.",
				"aliases": []any{"LIFECYCLE_LEGACY"},
			},
		},
	})
	if code, ok := registry.ResolveCode("LIFECYCLE_LEGACY"); !ok || code != "LIFECYCLE_NEW" {
		t.Fatalf("alias resolution = %q, %v", code, ok)
	}
	if _, ok := registry.ResolveCode("LIFECYCLE_OTHER"); ok {
		t.Fatalf("unknown code should not resolve")
	}
}

func TestMigratePreservesExistingFields(t *testing.T) {
	document := map[string]any{
		"schema_version": "0.2.0",
		"location": map[string]any{
			"document":   "sources/a.adoc",
			"artifact":   "sources/kept.adoc",
			"element_id": "clause-5",
			"pointer":    "/clause/5",
			"line":       3,
		},
		"metadata": map[string]any{"document": "keep"},
	}
	migrated := Migrate(document).(map[string]any)
	location := migrated["location"].(map[string]any)
	if location["artifact"] != "sources/kept.adoc" {
		t.Fatalf("artifact = %v", location["artifact"])
	}
	if location["pointer"] != "/clause/5" {
		t.Fatalf("pointer = %v", location["pointer"])
	}
	if _, present := location["pointer_scheme"]; present {
		t.Fatalf("pointer_scheme should not be set when pointer already exists: %v", location)
	}
	if _, present := location["document"]; present {
		t.Fatalf("document should be removed: %v", location)
	}
	metadata := migrated["metadata"].(map[string]any)
	if metadata["document"] != "keep" {
		t.Fatalf("metadata document was rewritten: %v", metadata)
	}
}

func TestMigrateRootLocation(t *testing.T) {
	migrated := Migrate(map[string]any{"document": "a.adoc", "span": map[string]any{"start": float64(1), "end": float64(4)}})
	location := migrated.(map[string]any)
	if location["artifact"] != "a.adoc" {
		t.Fatalf("artifact = %v", location["artifact"])
	}
	rng := location["range"].(map[string]any)
	if !reflect.DeepEqual(rng["start"], map[string]any{"offset": float64(1)}) {
		t.Fatalf("range start = %v", rng["start"])
	}
}

func TestToAgentContextTokenBoundary(t *testing.T) {
	diagnostic, err := DiagnosticFromMap(map[string]any{
		"code": "ACME_PARSE_ERROR", "severity": "error", "message": "m", "source": "acme",
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	unbounded, err := ToAgentContext([]*Diagnostic{diagnostic})
	if err != nil {
		t.Fatalf("agent: %v", err)
	}
	if token := agentTokenCount(unbounded); token <= 0 {
		t.Fatalf("token count = %d", token)
	} else {
		shown, err := ToAgentContext([]*Diagnostic{diagnostic}, token-1)
		if err != nil {
			t.Fatalf("agent budget: %v", err)
		}
		if !strings.HasPrefix(shown, "precono diagnostics: 0 of 1\n") {
			t.Fatalf("budget %d output = %q", token-1, shown)
		}
		shown, err = ToAgentContext([]*Diagnostic{diagnostic}, token)
		if err != nil {
			t.Fatalf("agent budget: %v", err)
		}
		if !strings.HasPrefix(shown, "precono diagnostics: 1 of 1\n") {
			t.Fatalf("budget %d output = %q", token, shown)
		}
	}
}

func TestCorrelationIDFromEnvPreservesTraceIDCase(t *testing.T) {
	id, ok := CorrelationIDFromEnv(map[string]string{
		"TRACEPARENT": "00-4BF92F3577B34DA6A3CE929D0E0E4736-00F067AA0BA902B7-01",
	})
	if !ok || id != "4BF92F3577B34DA6A3CE929D0E0E4736" {
		t.Fatalf("trace id = %q, %v", id, ok)
	}
}

func TestBaselineDefaultsAndValidation(t *testing.T) {
	baseline, err := ParseBaseline([]byte(`{}`))
	if err != nil {
		t.Fatalf("parse baseline: %v", err)
	}
	if baseline.SchemaVersion != SchemaVersion || len(baseline.Keys) != 0 {
		t.Fatalf("baseline = %+v", baseline)
	}
	if _, err := ParseBaseline([]byte(`{"keys": 3}`)); err == nil {
		t.Fatalf("expected invalid keys to fail")
	}
	if _, err := ParseBaseline([]byte(`[]`)); err == nil {
		t.Fatalf("expected non-object baseline to fail")
	}
}

func TestPolicyGrammarValidation(t *testing.T) {
	if _, err := PolicyFromMap(map[string]any{
		"schema_version": "0.3.0", "filter": "acme=unknown-level",
	}); err == nil {
		t.Fatalf("expected invalid filter level to fail")
	}
	if _, err := PolicyFromMap(map[string]any{
		"schema_version": "0.3.0", "routing": "acme=sink",
	}); err == nil {
		t.Fatalf("expected invalid routing rule to fail")
	}
	if _, err := PolicyFromMap(map[string]any{
		"schema_version": "0.3.0",
		"escalations":    []any{map[string]any{"selector": "bad-selector!", "severity": "error"}},
	}); err == nil {
		t.Fatalf("expected invalid escalation selector to fail")
	}
	if _, err := PolicyFromMap(map[string]any{"schema_version": "0.3.0", "unknown": true}); err == nil {
		t.Fatalf("expected unknown policy field to fail")
	}
}

func TestStreamOptionsRoundTrip(t *testing.T) {
	message := map[string]any{
		"code": "ACME_PARSE_ERROR", "severity": "error", "message": "m", "source": "acme",
	}
	text, err := EncodeStream([]any{message, message}, WithStartSeq(7), WithCorrelationID("c-1"))
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	envelopes, err := DecodeStream(text)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(envelopes) != 2 || *envelopes[0].Seq != 7 || *envelopes[1].Seq != 8 {
		t.Fatalf("sequence numbers = %v", envelopes)
	}
	if *envelopes[0].CorrelationID != "c-1" {
		t.Fatalf("correlation id = %v", *envelopes[0].CorrelationID)
	}
}

func TestApplyFixesUsesUnicodeScalarOffsets(t *testing.T) {
	result, err := ApplyFixes(map[string]string{"a.txt": "héllo 😀 world"}, []any{
		map[string]any{
			"code": "ACME_FIX", "severity": "error", "message": "m", "source": "acme",
			"fix": map[string]any{
				"applicability": "safe",
				"edits": []any{
					map[string]any{
						"location": map[string]any{
							"artifact": "a.txt",
							"range": map[string]any{
								"start": map[string]any{"offset": float64(8)},
								"end":   map[string]any{"offset": float64(13)},
							},
						},
						"replacement": "Precono",
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("apply fixes: %v", err)
	}
	if result.Sources["a.txt"] != "héllo 😀 Precono" {
		t.Fatalf("unicode offsets = %q", result.Sources["a.txt"])
	}
}

func TestProfileDigestIgnoresSignature(t *testing.T) {
	unsigned := map[string]any{
		"profile": "acme", "schema_version": "0.3.0", "source": "acme",
	}
	signed := map[string]any{
		"profile": "acme", "schema_version": "0.3.0", "source": "acme",
		"signature": map[string]any{"algorithm": "ed25519", "keyid": "k", "value": "v"},
	}
	first, err := ProfileDigest(unsigned)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	second, err := ProfileDigest(signed)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if first != second || first == "" {
		t.Fatalf("digests differ or empty: %q vs %q", first, second)
	}
}
