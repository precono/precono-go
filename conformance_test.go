package precono

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testsuiteDir = "testsuite"

func loadVectorFile(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testsuiteDir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	m, ok := doc.(map[string]any)
	if !ok {
		t.Fatalf("%s: expected a JSON object", name)
	}
	return m
}

func casesOf(t *testing.T, doc map[string]any) []map[string]any {
	t.Helper()
	raw, ok := doc["cases"].([]any)
	if !ok {
		t.Fatalf("vector file has no cases array")
	}
	out := make([]map[string]any, len(raw))
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("case %d is not an object", i)
		}
		out[i] = m
	}
	return out
}

func caseID(c map[string]any) string {
	id, _ := c["id"].(string)
	return id
}

func mustMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected object, got %T", v)
	}
	return m
}

func mustSlice(t *testing.T, v any) []any {
	t.Helper()
	s, ok := v.([]any)
	if !ok {
		t.Fatalf("expected array, got %T", v)
	}
	return s
}

func mustStrings(t *testing.T, v any) []string {
	t.Helper()
	items := mustSlice(t, v)
	out := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("expected string, got %T", item)
		}
		out[i] = s
	}
	return out
}

func stringMap(t *testing.T, v any) map[string]string {
	t.Helper()
	if v == nil {
		return nil
	}
	m := mustMap(t, v)
	out := map[string]string{}
	for key, value := range m {
		if s, ok := value.(string); ok {
			out[key] = s
		}
	}
	return out
}

func optionalString(c map[string]any, key string) (string, bool) {
	v, ok := c[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func jsonText(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "<unmarshallable>"
	}
	return string(data)
}

func assertJSONEqual(t *testing.T, actual, expected any) {
	t.Helper()
	normalized := normalizeJSON(actual)
	if !reflect.DeepEqual(normalized, expected) {
		t.Fatalf("JSON mismatch:\n got: %s\nwant: %s", jsonText(normalized), jsonText(expected))
	}
}

func assertExpectedErrors(t *testing.T, errs []ValidationError, expected any) {
	t.Helper()
	expectedList, _ := expected.([]any)
	if len(expectedList) == 0 {
		if len(errs) != 0 {
			t.Fatalf("expected no errors, got %v", errs)
		}
		return
	}
	pairs := ValidationErrors(errs)
	for _, item := range expectedList {
		m := mustMap(t, item)
		pointer, _ := m["pointer"].(string)
		keyword, _ := m["keyword"].(string)
		if !pairs.Has(pointer, keyword) {
			t.Fatalf("missing expected error (%q, %q); got %v", pointer, keyword, errs)
		}
	}
}

func parseTarget(t *testing.T, target string, input map[string]any) (any, error) {
	t.Helper()
	switch target {
	case "diagnostic":
		return DiagnosticFromMap(input)
	case "location":
		return LocationFromMap(input)
	case "channel":
		return ChannelFromMap(input)
	case "log_event":
		return LogEventFromMap(input)
	case "diagnostics":
		return DiagnosticsFromMap(input)
	case "stream_envelope":
		return StreamEnvelopeFromMap(input)
	case "provenance":
		return ProvenanceFromMap(input)
	case "policy":
		return PolicyFromMap(input)
	default:
		t.Fatalf("unknown target %q", target)
		return nil, nil
	}
}

func modelToMap(t *testing.T, model any) map[string]any {
	t.Helper()
	switch m := model.(type) {
	case *Diagnostic:
		return m.ToMap()
	case *Location:
		return m.ToMap()
	case *Channel:
		return m.ToMap()
	case *LogEvent:
		return m.ToMap()
	case *Diagnostics:
		return m.ToMap()
	case *StreamEnvelope:
		return m.ToMap()
	case *Provenance:
		return m.ToMap()
	case *Policy:
		return m.ToMap()
	default:
		t.Fatalf("unknown model type %T", model)
		return nil
	}
}

func modelUnmapped(t *testing.T, model any) map[string]any {
	t.Helper()
	var unmapped map[string]any
	switch m := model.(type) {
	case *Diagnostic:
		unmapped = m.Unmapped
	case *Location:
		unmapped = m.Unmapped
	case *Channel:
		unmapped = m.Unmapped
	case *LogEvent:
		unmapped = m.Unmapped
	case *Diagnostics:
		unmapped = m.Unmapped
	case *StreamEnvelope:
		unmapped = m.Unmapped
	default:
		t.Fatalf("model %T has no unmapped map", model)
	}
	if unmapped == nil {
		return map[string]any{}
	}
	return unmapped
}

func TestManifest(t *testing.T) {
	manifest := loadVectorFile(t, "manifest.json")
	if manifest["schema_version"] != SchemaVersion {
		t.Fatalf("manifest schema_version = %v, want %s", manifest["schema_version"], SchemaVersion)
	}
	files, ok := manifest["files"].(map[string]any)
	if !ok || len(files) != 18 {
		t.Fatalf("manifest files = %v, want 18 entries", manifest["files"])
	}
	for key, relative := range files {
		rel, _ := relative.(string)
		if _, err := os.Stat(filepath.Join(testsuiteDir, rel)); err != nil {
			t.Fatalf("vector file %s missing: %v", key, err)
		}
	}
}

func TestConformance(t *testing.T) {
	manifest := loadVectorFile(t, "manifest.json")
	files := mustMap(t, manifest["files"])

	load := func(key string) map[string]any {
		relative, _ := files[key].(string)
		return loadVectorFile(t, relative)
	}

	t.Run("valid", func(t *testing.T) {
		for _, c := range casesOf(t, load("valid")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				target := c["target"].(string)
				input := mustMap(t, c["input"])
				if errs := Validate(target, input); len(errs) != 0 {
					t.Fatalf("expected valid, got %v", errs)
				}
				if _, err := parseTarget(t, target, input); err != nil {
					t.Fatalf("parse failed: %v", err)
				}
			})
		}
	})

	t.Run("invalid", func(t *testing.T) {
		for _, c := range casesOf(t, load("invalid")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				target := c["target"].(string)
				input := c["input"].(map[string]any)
				errs := Validate(target, input)
				if len(errs) == 0 {
					t.Fatalf("expected validation errors")
				}
				assertExpectedErrors(t, errs, c["errors"])
				if _, err := parseTarget(t, target, input); err == nil {
					t.Fatalf("expected parse failure")
				}
			})
		}
	})

	t.Run("roundtrip", func(t *testing.T) {
		for _, c := range casesOf(t, load("roundtrip")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				target := c["target"].(string)
				input := mustMap(t, c["input"])
				output := mustMap(t, c["output"])
				model, err := parseTarget(t, target, input)
				if err != nil {
					t.Fatalf("parse failed: %v", err)
				}
				assertJSONEqual(t, modelToMap(t, model), output)
				// Serializing the parsed output again is idempotent.
				reparsed, err := parseTarget(t, target, output)
				if err != nil {
					t.Fatalf("reparse failed: %v", err)
				}
				assertJSONEqual(t, modelToMap(t, reparsed), output)
			})
		}
	})

	t.Run("jsonld", func(t *testing.T) {
		for _, c := range casesOf(t, load("jsonld")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				target := c["target"].(string)
				input := mustMap(t, c["input"])
				output := mustMap(t, c["output"])
				model, err := parseTarget(t, target, input)
				if err != nil {
					t.Fatalf("parse failed: %v", err)
				}
				assertJSONEqual(t, modelToMap(t, model), output)
				if len(modelUnmapped(t, model)) != 0 {
					t.Fatalf("JSON-LD keywords leaked into unmapped: %v", modelUnmapped(t, model))
				}
				reparsed, err := parseTarget(t, target, output)
				if err != nil {
					t.Fatalf("reparse failed: %v", err)
				}
				assertJSONEqual(t, modelToMap(t, reparsed), output)
			})
		}
	})

	t.Run("unmapped", func(t *testing.T) {
		for _, c := range casesOf(t, load("unmapped")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				target := c["target"].(string)
				input := mustMap(t, c["input"])
				model, err := parseTarget(t, target, input)
				if err != nil {
					t.Fatalf("parse failed: %v", err)
				}
				expectedUnmapped := mustMap(t, c["unmapped"])
				assertJSONEqual(t, modelUnmapped(t, model), expectedUnmapped)
				assertJSONEqual(t, modelToMap(t, model), c["output"])
			})
		}
	})

	t.Run("canonical", func(t *testing.T) {
		for _, c := range casesOf(t, load("canonical")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				got, err := CanonicalJSON(c["input"])
				if err != nil {
					t.Fatalf("canonical failed: %v", err)
				}
				if got != c["output"].(string) {
					t.Fatalf("canonical mismatch:\n got: %s\nwant: %s", got, c["output"])
				}
			})
		}
	})

	t.Run("enums", func(t *testing.T) {
		doc := load("enums")
		vocabularies := map[string][]string{
			"severity":       Severities,
			"level":          Levels,
			"status":         Statuses,
			"classification": Classifications,
			"applicability":  Applicabilities,
		}
		enums := mustMap(t, doc["enums"])
		for name := range enums {
			name := name
			entry := mustMap(t, enums[name])
			t.Run(name, func(t *testing.T) {
				accepted := mustStrings(t, entry["accepted"])
				if !reflect.DeepEqual(vocabularies[name], accepted) {
					t.Fatalf("%s values = %v, want %v", name, vocabularies[name], accepted)
				}
				for _, rejected := range mustSlice(t, entry["rejected"]) {
					rejected := rejected.(string)
					check := func(target string, value map[string]any, pointer string) {
						t.Helper()
						errs := Validate(target, value)
						if !ValidationErrors(errs).Has(pointer, "enum") {
							t.Fatalf("%s rejected %q: expected ( %q, enum ), got %v", name, rejected, pointer, errs)
						}
					}
					switch name {
					case "severity":
						check("diagnostic", map[string]any{
							"code": "ACME_PARSE_ERROR", "severity": rejected,
							"message": "m", "source": "acme",
						}, "/severity")
					case "status":
						check("diagnostic", map[string]any{
							"code": "ACME_PARSE_ERROR", "severity": "error",
							"message": "m", "source": "acme", "status": rejected,
						}, "/status")
					case "classification":
						check("diagnostic", map[string]any{
							"code": "ACME_PARSE_ERROR", "severity": "error",
							"message": "m", "source": "acme", "classification": rejected,
						}, "/classification")
						check("channel", map[string]any{
							"name": "globex.compile", "level": "info", "source": "globex",
							"classification": rejected,
						}, "/classification")
						check("log_event", map[string]any{
							"timestamp": "2026-12-29T02:00:00Z", "channel": "globex.compile",
							"level": "info", "classification": rejected,
						}, "/classification")
					case "applicability":
						check("diagnostic", map[string]any{
							"code": "ACME_PARSE_ERROR", "severity": "error",
							"message": "m", "source": "acme",
							"fix": map[string]any{"applicability": rejected, "edits": []any{}},
						}, "/fix/applicability")
					case "level":
						check("channel", map[string]any{
							"name": "globex.compile", "level": rejected, "source": "globex",
						}, "/level")
					}
				}
			})
		}
	})

	t.Run("profiles", func(t *testing.T) {
		doc := load("profiles")
		profiles := mustMap(t, doc["profiles"])
		for _, c := range casesOf(t, doc) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				var errs []ValidationError
				if c["validate"] == "profile" {
					var profile map[string]any
					if key, ok := c["profile"].(string); ok {
						profile = mustMap(t, profiles[key])
					} else {
						profile = mustMap(t, c["profile"])
					}
					errs = ValidateProfile(profile)
				} else {
					var registered []map[string]any
					for _, ref := range mustSlice(t, c["profile_refs"]) {
						registered = append(registered, mustMap(t, profiles[ref.(string)]))
					}
					strict, _ := c["strict"].(bool)
					errs = ValidateWithRegistry(c["target"].(string), c["input"], registered, strict)
				}
				assertExpectedErrors(t, errs, c["errors"])
			})
		}
		t.Run("registry-aggregates-profiles", func(t *testing.T) {
			registry := NewRegistry(mustMap(t, profiles["acme"]), mustMap(t, profiles["globex"]))
			if !reflect.DeepEqual(registry.Sources(), []string{"acme", "globex"}) {
				t.Fatalf("sources = %v", registry.Sources())
			}
			if _, ok := registry.Codes()["ACME_PARSE_ERROR"]; !ok {
				t.Fatalf("acme code missing from registry codes")
			}
			if _, ok := registry.Extensions()["acme.record_id"]; !ok {
				t.Fatalf("acme.record_id missing from registry extensions")
			}
			if len(registry.Channels()) != 2 {
				t.Fatalf("channels = %v", registry.Channels())
			}
			errs := registry.Validate("diagnostic", map[string]any{
				"code": "ACME_PARSE_ERROR", "severity": "error",
				"message": "Parse failed.", "source": "acme",
			}, false)
			if len(errs) != 0 {
				t.Fatalf("expected no errors, got %v", errs)
			}
		})
	})

	t.Run("projections", func(t *testing.T) {
		project := func(target string, value any, documents map[string]string) any {
			switch target {
			case "sarif":
				return ToSARIF(value)
			case "lsp":
				return ToLSP(value, documents)
			case "lsp_code_actions":
				return ToLSPCodeActions(value, documents)
			case "otlp":
				return ToOTLP(value)
			default:
				t.Fatalf("unknown projection target %q", target)
				return nil
			}
		}
		for _, c := range casesOf(t, load("projections")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				target := c["target"].(string)
				documents := stringMap(t, c["documents"])
				input := c["input"]
				assertJSONEqual(t, project(target, input, documents), c["output"])
				model, err := DiagnosticsFromMap(mustMap(t, input))
				if err != nil {
					t.Fatalf("parse input failed: %v", err)
				}
				assertJSONEqual(t, project(target, model, documents), c["output"])
			})
		}
	})

	t.Run("derived", func(t *testing.T) {
		for _, c := range casesOf(t, load("derived")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				operation := c["operation"].(string)
				digest, hasDigest := optionalString(c, "input_digest")
				switch operation {
				case "content_key":
					input := mustMap(t, c["input"])
					diagnostic, err := DiagnosticFromMap(input)
					if err != nil {
						t.Fatalf("parse failed: %v", err)
					}
					var got string
					if hasDigest {
						got, err = ContentKey(diagnostic, digest)
					} else {
						got, err = ContentKey(diagnostic)
					}
					if err != nil {
						t.Fatalf("content_key failed: %v", err)
					}
					if got != c["output"] {
						t.Fatalf("content_key = %s, want %v", got, c["output"])
					}
					var got2 string
					if hasDigest {
						got2, err = ContentKey(input, digest)
					} else {
						got2, err = ContentKey(input)
					}
					if err != nil || got2 != c["output"] {
						t.Fatalf("content_key(map) = %s, %v; want %v", got2, err, c["output"])
					}
				case "filter_by_artifacts":
					artifacts := mustStrings(t, c["artifacts"])
					filtered, err := FilterByArtifacts(c["input"], artifacts)
					if err != nil {
						t.Fatalf("filter_by_artifacts failed: %v", err)
					}
					out := make([]any, len(filtered))
					for i, d := range filtered {
						out[i] = d.ToMap()
					}
					assertJSONEqual(t, out, c["output"])
				case "baseline_diff":
					baseline, err := BaselineFromMap(mustMap(t, c["baseline"]))
					if err != nil {
						t.Fatalf("baseline parse failed: %v", err)
					}
					var diff map[string]any
					if hasDigest {
						diff, err = baseline.Diff(c["input"], digest)
					} else {
						diff, err = baseline.Diff(c["input"])
					}
					if err != nil {
						t.Fatalf("baseline diff failed: %v", err)
					}
					assertJSONEqual(t, diff, c["output"])
				case "baseline_update":
					rawBaseline, ok := c["baseline"]
					if !ok {
						rawBaseline = map[string]any{"schema_version": SchemaVersion, "keys": map[string]any{}}
					}
					baseline, err := BaselineFromMap(mustMap(t, rawBaseline))
					if err != nil {
						t.Fatalf("baseline parse failed: %v", err)
					}
					var updated *Baseline
					if hasDigest {
						updated, err = baseline.Update(c["input"], digest)
					} else {
						updated, err = baseline.Update(c["input"])
					}
					if err != nil {
						t.Fatalf("baseline update failed: %v", err)
					}
					assertJSONEqual(t, updated.ToMap(), c["output"])
				case "escalate_multiplicity":
					var escalated []*Diagnostic
					var err error
					if hasDigest {
						escalated, err = EscalateMultiplicity(c["input"], digest)
					} else {
						escalated, err = EscalateMultiplicity(c["input"])
					}
					if err != nil {
						t.Fatalf("escalate failed: %v", err)
					}
					out := make([]any, len(escalated))
					for i, d := range escalated {
						out[i] = d.ToMap()
					}
					assertJSONEqual(t, out, c["output"])
				case "profile_digest":
					got, err := ProfileDigest(mustMap(t, c["input"]))
					if err != nil {
						t.Fatalf("profile_digest failed: %v", err)
					}
					if got != c["output"] {
						t.Fatalf("profile_digest = %s, want %v", got, c["output"])
					}
				case "attestation":
					tool := mustMap(t, c["tool"])
					got, err := Attestation(mustMap(t, c["input"]), tool, digest)
					if err != nil {
						t.Fatalf("attestation failed: %v", err)
					}
					assertJSONEqual(t, got, c["output"])
					model, err := DiagnosticsFromMap(mustMap(t, c["input"]))
					if err != nil {
						t.Fatalf("parse failed: %v", err)
					}
					got2, err := Attestation(model, tool, digest)
					if err != nil {
						t.Fatalf("attestation(model) failed: %v", err)
					}
					assertJSONEqual(t, got2, c["output"])
				case "resolve_code":
					var profiles []map[string]any
					for _, item := range mustSlice(t, c["profiles"]) {
						profiles = append(profiles, mustMap(t, item))
					}
					registry := NewRegistry(profiles...)
					resolved, ok := registry.ResolveCode(c["code"].(string))
					if c["output"] == nil {
						if ok {
							t.Fatalf("resolve_code = %q, want nil", resolved)
						}
					} else if !ok || resolved != c["output"] {
						t.Fatalf("resolve_code = %q, %v; want %v", resolved, ok, c["output"])
					}
				case "describe_profile":
					assertJSONEqual(t, DescribeProfile(mustMap(t, c["input"])), c["output"])
				default:
					t.Fatalf("unknown derived operation %q", operation)
				}
			})
		}
	})

	t.Run("policy", func(t *testing.T) {
		for _, c := range casesOf(t, load("policy")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				policy, err := PolicyFromMap(mustMap(t, c["policy"]))
				if err != nil {
					t.Fatalf("policy parse failed: %v", err)
				}
				now := c["now"].(string)
				switch c["operation"] {
				case "evaluate_policy":
					decision, err := EvaluatePolicy(policy, c["message"], now)
					if err != nil {
						t.Fatalf("evaluate failed: %v", err)
					}
					assertJSONEqual(t, decision.ToMap(), c["output"])
				case "apply_policy":
					decisions, err := ApplyPolicy(policy, mustSlice(t, c["messages"]), now)
					if err != nil {
						t.Fatalf("apply failed: %v", err)
					}
					out := make([]any, len(decisions))
					for i, d := range decisions {
						out[i] = d.ToMap()
					}
					assertJSONEqual(t, out, c["output"])
				default:
					t.Fatalf("unknown policy operation %v", c["operation"])
				}
			})
		}
	})

	t.Run("stream", func(t *testing.T) {
		for _, c := range casesOf(t, load("stream")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				operation := c["operation"].(string)
				switch operation {
				case "encode_stream":
					opts := []StreamOption{}
					if options, ok := c["options"].(map[string]any); ok {
						if ts, ok := optionalString(options, "timestamp"); ok {
							opts = append(opts, WithTimestamp(ts))
						}
						if cid, ok := optionalString(options, "correlation_id"); ok {
							opts = append(opts, WithCorrelationID(cid))
						}
						if process, ok := options["process"].(map[string]any); ok {
							opts = append(opts, WithProcess(process))
						}
						if startSeq, ok := intValue(options["start_seq"]); ok {
							opts = append(opts, WithStartSeq(startSeq))
						}
					}
					got, err := EncodeStream(c["input"], opts...)
					if err != nil {
						t.Fatalf("encode_stream failed: %v", err)
					}
					if got != c["output"].(string) {
						t.Fatalf("encode_stream mismatch:\n got: %q\nwant: %q", got, c["output"])
					}
				case "decode_stream":
					envelopes, err := DecodeStream(c["input"].(string))
					if err != nil {
						t.Fatalf("decode_stream failed: %v", err)
					}
					out := make([]any, len(envelopes))
					for i, envelope := range envelopes {
						out[i] = envelope.ToMap()
					}
					assertJSONEqual(t, out, c["output"])
				case "sink_from_env":
					got := SinkFromEnv(stringMap(t, c["env"]))
					if got != c["output"] {
						t.Fatalf("sink_from_env = %q, want %v", got, c["output"])
					}
				case "correlation_id_from_env":
					got, ok := CorrelationIDFromEnv(stringMap(t, c["env"]))
					if c["output"] == nil {
						if ok {
							t.Fatalf("correlation_id_from_env = %q, want nil", got)
						}
					} else if !ok || got != c["output"] {
						t.Fatalf("correlation_id_from_env = %q, %v; want %v", got, ok, c["output"])
					}
				default:
					t.Fatalf("unknown stream operation %q", operation)
				}
			})
		}
	})

	t.Run("federation", func(t *testing.T) {
		for _, c := range casesOf(t, load("federation")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				switch c["operation"] {
				case "negotiate_schema":
					offered := mustStrings(t, c["offered"])
					supported := mustStrings(t, c["supported"])
					got, ok := NegotiateSchema(offered, supported)
					if c["output"] == nil {
						if ok {
							t.Fatalf("negotiate_schema = %q, want nil", got)
						}
					} else if !ok || got != c["output"] {
						t.Fatalf("negotiate_schema = %q, %v; want %v", got, ok, c["output"])
					}
				case "profile_trust":
					trusted := stringMap(t, c["trusted_keys"])
					revoked := mustStrings(t, c["revoked_keyids"])
					got, err := ProfileTrust(mustMap(t, c["profile"]), trusted, revoked)
					if err != nil {
						t.Fatalf("profile_trust failed: %v", err)
					}
					if got != c["output"] {
						t.Fatalf("profile_trust = %q, want %v", got, c["output"])
					}
				default:
					t.Fatalf("unknown federation operation %v", c["operation"])
				}
			})
		}
	})

	t.Run("fixes", func(t *testing.T) {
		for _, c := range casesOf(t, load("fixes")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				sources := stringMap(t, c["sources"])
				unsafe, _ := c["unsafe"].(bool)
				result, err := ApplyFixes(sources, c["diagnostics"], unsafe)
				if err != nil {
					t.Fatalf("apply_fixes failed: %v", err)
				}
				assertJSONEqual(t, result.ToMap(), c["output"])
			})
		}
	})

	t.Run("agent", func(t *testing.T) {
		for _, c := range casesOf(t, load("agent")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				var got string
				var err error
				if c["budget"] == nil {
					got, err = ToAgentContext(c["diagnostics"])
				} else {
					budget, _ := intValue(c["budget"])
					got, err = ToAgentContext(c["diagnostics"], budget)
				}
				if err != nil {
					t.Fatalf("to_agent_context failed: %v", err)
				}
				if got != c["output"].(string) {
					t.Fatalf("to_agent_context mismatch:\n got: %q\nwant: %q", got, c["output"])
				}
			})
		}
	})

	t.Run("migrate", func(t *testing.T) {
		for _, c := range casesOf(t, load("migrate")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				got := Migrate(c["input"])
				assertJSONEqual(t, got, c["output"])
			})
		}
	})

	t.Run("ci_outputs", func(t *testing.T) {
		for _, c := range casesOf(t, load("ci_outputs")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				var got string
				switch c["operation"] {
				case "github_annotations":
					got = ToGitHubAnnotations(c["diagnostics"])
				case "junit":
					got = ToJUnit(c["diagnostics"])
				case "checkstyle":
					got = ToCheckstyle(c["diagnostics"])
				case "codeclimate":
					got = ToCodeClimate(c["diagnostics"])
				default:
					t.Fatalf("unknown ci_outputs operation %v", c["operation"])
				}
				if got != c["output"].(string) {
					t.Fatalf("ci output mismatch:\n got: %q\nwant: %q", got, c["output"])
				}
			})
		}
	})

	t.Run("sarif_import", func(t *testing.T) {
		for _, c := range casesOf(t, load("sarif_import")) {
			c := c
			t.Run(caseID(c), func(t *testing.T) {
				got := FromSarif(c["input"])
				assertJSONEqual(t, got, c["output"])
			})
		}
	})
}
