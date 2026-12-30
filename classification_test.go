package precono

import (
	"reflect"
	"strings"
	"testing"
)

func TestClassificationRank(t *testing.T) {
	cases := map[string]int{"public": 0, "internal": 1, "private": 2, "secret": 3, "": 0}
	for label, want := range cases {
		got, err := ClassificationRank(label)
		if err != nil || got != want {
			t.Fatalf("ClassificationRank(%q) = %d, %v; want %d", label, got, err, want)
		}
	}
	if _, err := ClassificationRank("confidential"); err == nil {
		t.Fatalf("expected an error for an unknown classification label")
	}
}

func TestMostRestrictiveClassification(t *testing.T) {
	got, err := MostRestrictiveClassification("internal", "secret", "public")
	if err != nil || got != "secret" {
		t.Fatalf("most restrictive = %q, %v", got, err)
	}
	got, err = MostRestrictiveClassification("", "")
	if err != nil || got != "" {
		t.Fatalf("no labels = %q, %v", got, err)
	}
	if _, err := MostRestrictiveClassification("confidential"); err == nil {
		t.Fatalf("expected an error for an unknown classification label")
	}
	if resolve := ResolveClassification; resolve == nil {
		t.Fatalf("ResolveClassification alias is nil")
	}
}

func TestEffectiveClassification(t *testing.T) {
	profiles := []map[string]any{
		{
			"profile": "acme",
			"extensions": map[string]any{
				"acme.secret_field": map[string]any{"type": "string", "classification": "secret"},
				"acme.location_ext": map[string]any{"type": "string", "classification": "private"},
			},
			"channels": []any{
				map[string]any{"name": "acme.parse", "level": "info", "source": "acme", "classification": "private"},
			},
		},
	}

	got, err := EffectiveClassification(map[string]any{
		"code": "ACME_X", "severity": "error", "message": "m", "source": "acme",
		"classification": "internal",
		"metadata":       map[string]any{"acme.secret_field": "value"},
	}, profiles...)
	if err != nil || got != "secret" {
		t.Fatalf("effective = %q, %v; want secret", got, err)
	}

	got, err = EffectiveClassification(map[string]any{
		"timestamp": "2026-12-29T02:00:00Z", "channel": "acme.parse", "level": "info",
	}, profiles...)
	if err != nil || got != "private" {
		t.Fatalf("channel effective = %q, %v; want private", got, err)
	}

	got, err = EffectiveClassification(map[string]any{
		"code": "ACME_X", "severity": "error", "message": "m", "source": "acme",
		"location": map[string]any{"artifact": "a.adoc", "acme.location_ext": "x"},
	}, profiles...)
	if err != nil || got != "private" {
		t.Fatalf("location effective = %q, %v; want private", got, err)
	}

	got, err = EffectiveClassification(map[string]any{"code": "ACME_X"})
	if err != nil || got != "public" {
		t.Fatalf("default effective = %q, %v; want public", got, err)
	}
}

func TestRedactValueAndFields(t *testing.T) {
	if value, _ := RedactValue("x", "secret", "public"); value != Redacted {
		t.Fatalf("secret value = %v", value)
	}
	if value, _ := RedactValue("x", "public", "public"); value != "x" {
		t.Fatalf("public value = %v", value)
	}
	if value, _ := RedactValue("x", "", "public"); value != "x" {
		t.Fatalf("unclassified value = %v", value)
	}
	if _, err := RedactValue("x", "confidential", "public"); err == nil {
		t.Fatalf("expected an error for an unknown label")
	}

	record := map[string]any{"a": "secret-value", "b": "public-value", "c": "other"}
	redacted, err := RedactFields(record, map[string]string{"a": "secret", "b": "public"}, "public")
	if err != nil {
		t.Fatalf("redact fields: %v", err)
	}
	if redacted["a"] != Redacted || redacted["b"] != "public-value" || redacted["c"] != "other" {
		t.Fatalf("redacted fields = %v", redacted)
	}
	if record["a"] != "secret-value" {
		t.Fatalf("input record was mutated: %v", record)
	}
}

func TestRedactMessageDiagnostic(t *testing.T) {
	diagnostic, err := DiagnosticFromMap(map[string]any{
		"code":           "ACME_X",
		"severity":       "error",
		"message":        "sensitive",
		"source":         "acme",
		"classification": "secret",
		"notes":          []any{"note"},
		"metadata":       map[string]any{"key": "value"},
		"location": map[string]any{
			"artifact": "a.adoc",
			"context":  "snippet",
			"acme.ext": "extension-value",
		},
		"fix": map[string]any{
			"applicability": "safe",
			"rationale":     "why",
			"edits": []any{
				map[string]any{
					"location":    map[string]any{"artifact": "a.adoc"},
					"replacement": "text",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	redactedValue, err := RedactMessage(diagnostic, "public")
	if err != nil {
		t.Fatalf("redact: %v", err)
	}
	redacted, ok := redactedValue.(*Diagnostic)
	if !ok {
		t.Fatalf("expected *Diagnostic, got %T", redactedValue)
	}
	if redacted.Message != Redacted {
		t.Fatalf("message = %q", redacted.Message)
	}
	if len(redacted.Notes) != 1 || redacted.Notes[0] != Redacted {
		t.Fatalf("notes = %v", redacted.Notes)
	}
	if redacted.Metadata["key"] != Redacted {
		t.Fatalf("metadata = %v", redacted.Metadata)
	}
	if redacted.Location == nil || redacted.Location.Context == nil || *redacted.Location.Context != Redacted {
		t.Fatalf("location context = %+v", redacted.Location)
	}
	if redacted.Location.Unmapped["acme.ext"] != Redacted {
		t.Fatalf("location extension = %v", redacted.Location.Unmapped)
	}
	if redacted.Fix["rationale"] != Redacted {
		t.Fatalf("fix rationale = %v", redacted.Fix["rationale"])
	}
	edits := redacted.Fix["edits"].([]any)
	if edits[0].(map[string]any)["replacement"] != Redacted {
		t.Fatalf("fix replacement = %v", edits[0])
	}

	// A label below the maximum leaves the content untouched.
	unchangedValue, err := RedactMessage(diagnostic, "secret")
	if err != nil {
		t.Fatalf("redact at secret: %v", err)
	}
	unchanged := unchangedValue.(*Diagnostic)
	if unchanged.Message != "sensitive" {
		t.Fatalf("message changed at maximum label: %q", unchanged.Message)
	}

	// Mappings are redacted in place on a copy.
	redactedMapValue, err := RedactMessage(map[string]any{
		"code": "ACME_X", "severity": "error", "message": "sensitive", "source": "acme",
		"classification": "secret",
	}, "public")
	if err != nil {
		t.Fatalf("redact map: %v", err)
	}
	if redactedMapValue.(map[string]any)["message"] != Redacted {
		t.Fatalf("map message = %v", redactedMapValue)
	}

	if _, err := RedactMessage(diagnostic, "confidential"); err == nil {
		t.Fatalf("expected an error for an unknown maximum label")
	}
	if _, err := RedactMessage(42, "public"); err == nil {
		t.Fatalf("expected an error for an unsupported message")
	}
}

func TestRestrictSinksAndSinkPolicy(t *testing.T) {
	message := map[string]any{
		"code": "ACME_X", "severity": "error", "message": "m", "source": "acme",
		"classification": "private",
	}
	allowed, err := RestrictSinks([]string{"a", "b", "c"}, message,
		map[string]string{"a": "public", "b": "secret"}, "internal")
	if err != nil {
		t.Fatalf("restrict sinks: %v", err)
	}
	if !reflect.DeepEqual(allowed, []string{"b"}) {
		t.Fatalf("allowed sinks = %v", allowed)
	}

	policy := SinkPolicy{MaxClassification: "internal"}
	if ok, err := policy.Allows(message); err != nil || ok {
		t.Fatalf("private message allowed by internal policy: %v, %v", ok, err)
	}
	public := map[string]any{"code": "ACME_X", "severity": "error", "message": "m", "source": "acme"}
	if ok, err := policy.Allows(public); err != nil || !ok {
		t.Fatalf("public message denied by internal policy: %v, %v", ok, err)
	}
	restricted, err := policy.Restrict(message)
	if err != nil {
		t.Fatalf("restrict: %v", err)
	}
	if restricted.(map[string]any)["message"] != Redacted {
		t.Fatalf("restricted message = %v", restricted)
	}
	if _, err := policy.Restrict(42); err == nil {
		t.Fatalf("expected an error for an unsupported message")
	}
	if !strings.Contains(Redacted, "redacted") {
		t.Fatalf("unexpected redaction placeholder %q", Redacted)
	}
}
