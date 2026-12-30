package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/precono/precono-go"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(data)
}

func decodeAny(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("invalid JSON %q: %v", text, err)
	}
	return value
}

func TestVersionAndUsage(t *testing.T) {
	code, stdout, _ := runCLI(t, "version")
	if code != 0 || stdout != precono.Version+"\n" {
		t.Fatalf("version: code=%d stdout=%q", code, stdout)
	}
	code, _, _ = runCLI(t, "--version")
	if code != 0 {
		t.Fatalf("--version: code=%d", code)
	}
	code, _, stderr := runCLI(t)
	if code != 2 || !strings.Contains(stderr, "Usage: precono") {
		t.Fatalf("no args: code=%d stderr=%q", code, stderr)
	}
	code, _, _ = runCLI(t, "bogus")
	if code != 2 {
		t.Fatalf("unknown command: code=%d", code)
	}
	code, stdout, _ = runCLI(t, "--help")
	if code != 0 || !strings.Contains(stdout, "validate") {
		t.Fatalf("--help: code=%d stdout=%q", code, stdout)
	}
}

func TestSchemaCommand(t *testing.T) {
	code, stdout, _ := runCLI(t, "schema")
	if code != 0 {
		t.Fatalf("schema list: code=%d", code)
	}
	names := strings.Fields(stdout)
	required := []string{"diagnostic", "location", "channel", "log_event", "diagnostics", "provenance", "stream_envelope", "policy", "profile", "enums", "dictionary_data", "manifest"}
	for _, name := range required {
		found := false
		for _, candidate := range names {
			if candidate == name {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("schema targets missing %q: %v", name, names)
		}
	}
	code, stdout, _ = runCLI(t, "schema", "diagnostic")
	if code != 0 || !strings.Contains(stdout, "Precono Diagnostic") {
		t.Fatalf("schema diagnostic: code=%d", code)
	}
	code, stdout, _ = runCLI(t, "schema", "enums")
	if code != 0 || !strings.Contains(stdout, `"severity"`) {
		t.Fatalf("schema enums: code=%d", code)
	}
	code, _, _ = runCLI(t, "schema", "nope")
	if code != 2 {
		t.Fatalf("schema nope: code=%d", code)
	}
}

func TestCanonicalizeCommand(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "doc.json", `{"b":1,"a":{"d":[3,2,1],"c":true}}`)
	code, stdout, _ := runCLI(t, "canonicalize", path)
	if code != 0 || stdout != "{\"a\":{\"c\":true,\"d\":[3,2,1]},\"b\":1}\n" {
		t.Fatalf("canonicalize: code=%d stdout=%q", code, stdout)
	}
	bad := writeTempFile(t, dir, "bad.json", "{not json")
	code, _, _ = runCLI(t, "canonicalize", bad)
	if code != 1 {
		t.Fatalf("canonicalize invalid: code=%d", code)
	}
	code, _, _ = runCLI(t, "canonicalize", filepath.Join(dir, "missing.json"))
	if code != 2 {
		t.Fatalf("canonicalize missing: code=%d", code)
	}
	code, _, _ = runCLI(t, "canonicalize")
	if code != 2 {
		t.Fatalf("canonicalize no args: code=%d", code)
	}
}

const validDiagnostic = `{"code":"ACME_PARSE_ERROR","severity":"error","message":"Bad token","source":"acme"}`

func TestValidateCommand(t *testing.T) {
	dir := t.TempDir()
	valid := writeTempFile(t, dir, "valid.json", validDiagnostic)
	code, stdout, stderr := runCLI(t, "validate", valid)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("validate valid: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	invalid := writeTempFile(t, dir, "invalid.json",
		`{"code":"ACME_PARSE_ERROR","severity":"critical","message":"m","source":"acme"}`)
	code, stdout, _ = runCLI(t, "validate", invalid)
	if code != 1 || !strings.Contains(stdout, "/severity [enum]") {
		t.Fatalf("validate invalid: code=%d stdout=%q", code, stdout)
	}

	unknown := writeTempFile(t, dir, "unknown.json", `{"foo":1}`)
	code, _, _ = runCLI(t, "validate", unknown)
	if code != 1 {
		t.Fatalf("validate unknown target: code=%d", code)
	}

	// JSONL: one valid and one invalid line.
	jsonl := writeTempFile(t, dir, "lines.jsonl", validDiagnostic+"\n\n"+`{"severity":"error","message":"m","source":"acme"}`+"\n")
	code, stdout, _ = runCLI(t, "validate", jsonl)
	if code != 1 || !strings.Contains(stdout, "/code [required]") {
		t.Fatalf("validate jsonl: code=%d stdout=%q", code, stdout)
	}

	// JSON array of documents.
	array := writeTempFile(t, dir, "array.json", "["+validDiagnostic+","+validDiagnostic+"]")
	code, _, _ = runCLI(t, "validate", array)
	if code != 0 {
		t.Fatalf("validate array: code=%d", code)
	}

	// Stream envelope document target (carries timestamp at envelope level).
	envelope := writeTempFile(t, dir, "envelope.json",
		`{"timestamp":"2026-12-29T02:00:00Z","message":`+validDiagnostic+`}`)
	code, stdout, _ = runCLI(t, "validate", envelope)
	if code != 0 {
		t.Fatalf("validate envelope: code=%d stdout=%q", code, stdout)
	}

	// Provenance and policy document targets.
	provenance := writeTempFile(t, dir, "provenance.json",
		`{"tool":{"name":"acme"},"schema_version":"0.3.0","input_digest":{"algorithm":"sha256","value":"`+strings.Repeat("a", 64)+`"}}`)
	code, stdout, _ = runCLI(t, "validate", provenance)
	if code != 0 {
		t.Fatalf("validate provenance: code=%d stdout=%q", code, stdout)
	}
	policy := writeTempFile(t, dir, "policy.json", `{"schema_version":"0.3.0","filter":"acme=warn"}`)
	code, stdout, _ = runCLI(t, "validate", policy)
	if code != 0 {
		t.Fatalf("validate policy: code=%d stdout=%q", code, stdout)
	}

	code, _, _ = runCLI(t, "validate", filepath.Join(dir, "missing.json"))
	if code != 2 {
		t.Fatalf("validate missing file: code=%d", code)
	}
	code, _, _ = runCLI(t, "validate")
	if code != 2 {
		t.Fatalf("validate no files: code=%d", code)
	}
}

func TestValidateProfileRegistryStrict(t *testing.T) {
	dir := t.TempDir()
	profile := map[string]any{
		"profile":        "acme",
		"schema_version": "0.3.0",
		"source":         "acme",
		"codes": map[string]any{
			"ACME_KNOWN": map[string]any{"source": "acme", "summary": "Known code."},
		},
		"extensions": map[string]any{
			"acme.record_id": map[string]any{"type": "string"},
		},
	}
	profilePath := writeTempFile(t, dir, "profile.json", mustJSON(t, profile))
	registryPath := writeTempFile(t, dir, "registry.json", mustJSON(t, map[string]any{
		"profiles": map[string]any{"acme": profile},
	}))
	diagnostic := map[string]any{
		"code": "ACME_OTHER", "severity": "error", "message": "m", "source": "acme",
	}
	diagPath := writeTempFile(t, dir, "diag.json", mustJSON(t, diagnostic))

	code, stdout, _ := runCLI(t, "validate", "--profile", profilePath, diagPath)
	if code != 0 {
		t.Fatalf("non-strict: code=%d stdout=%q", code, stdout)
	}
	code, stdout, _ = runCLI(t, "validate", "--profile", profilePath, "--strict", diagPath)
	if code != 1 || !strings.Contains(stdout, "/code [unknown_code]") {
		t.Fatalf("strict: code=%d stdout=%q", code, stdout)
	}
	code, stdout, _ = runCLI(t, "validate", "--registry", registryPath, "--strict", diagPath)
	if code != 1 || !strings.Contains(stdout, "/code [unknown_code]") {
		t.Fatalf("strict registry: code=%d stdout=%q", code, stdout)
	}

	// Undeclared extension through the registry.
	extDiag := map[string]any{
		"code": "ACME_KNOWN", "severity": "error", "message": "m", "source": "acme",
		"metadata": map[string]any{"acme.undeclared": "x"},
	}
	extPath := writeTempFile(t, dir, "ext.json", mustJSON(t, extDiag))
	code, stdout, _ = runCLI(t, "validate", "--profile", profilePath, extPath)
	if code != 1 || !strings.Contains(stdout, "/metadata/acme.undeclared [undeclared_extension]") {
		t.Fatalf("undeclared extension: code=%d stdout=%q", code, stdout)
	}
}

func TestCollectCommand(t *testing.T) {
	dir := t.TempDir()
	diag1 := writeTempFile(t, dir, "d1.json", validDiagnostic)
	envelope := writeTempFile(t, dir, "env.jsonl",
		`{"seq":0,"message":`+validDiagnostic+`}`+"\n"+
			`{"seq":1,"message":{"schema_version":"0.3.0","diagnostics":[`+validDiagnostic+`]}}`+"\n")
	payload := writeTempFile(t, dir, "payload.json", `{"diagnostics":[`+validDiagnostic+`]}`)

	code, stdout, stderr := runCLI(t, "collect", "--merge", diag1, envelope, payload)
	if code != 0 {
		t.Fatalf("collect: code=%d stderr=%q", code, stderr)
	}
	value := decodeAny(t, stdout).(map[string]any)
	if value["schema_version"] != "0.3.0" {
		t.Fatalf("collect schema_version = %v", value["schema_version"])
	}
	items, _ := value["diagnostics"].([]any)
	if len(items) != 4 {
		t.Fatalf("collect diagnostics count = %d, want 4", len(items))
	}

	outPath := filepath.Join(dir, "out.json")
	code, stdout, _ = runCLI(t, "collect", "--merge", "--output", outPath, diag1)
	if code != 0 || stdout != "" {
		t.Fatalf("collect --output: code=%d stdout=%q", code, stdout)
	}
	data, err := os.ReadFile(outPath)
	if err != nil || !strings.Contains(string(data), `"ACME_PARSE_ERROR"`) {
		t.Fatalf("collect output file: %v, %q", err, string(data))
	}

	code, _, _ = runCLI(t, "collect", diag1)
	if code != 2 {
		t.Fatalf("collect without --merge: code=%d", code)
	}
	code, _, _ = runCLI(t, "collect", "--merge")
	if code != 2 {
		t.Fatalf("collect without files: code=%d", code)
	}
	bad := writeTempFile(t, dir, "bad.json", `{"code":"ACME_PARSE_ERROR","severity":"nope","message":"m","source":"acme"}`)
	code, _, _ = runCLI(t, "collect", "--merge", bad)
	if code != 1 {
		t.Fatalf("collect invalid document: code=%d", code)
	}
}

func TestMigrateCommand(t *testing.T) {
	dir := t.TempDir()
	input := writeTempFile(t, dir, "old.json",
		`{"schema_version":"0.1.0","code":"ACME_PARSE_ERROR","severity":"error","message":"Bad token","source":"acme","location":{"document":"sources/a.adoc","line":42,"column":3}}`)
	code, stdout, stderr := runCLI(t, "migrate", input)
	if code != 0 {
		t.Fatalf("migrate: code=%d stderr=%q", code, stderr)
	}
	expected := map[string]any{
		"schema_version": "0.3.0",
		"code":           "ACME_PARSE_ERROR",
		"severity":       "error",
		"message":        "Bad token",
		"source":         "acme",
		"location": map[string]any{
			"artifact": "sources/a.adoc",
			"range": map[string]any{
				"start": map[string]any{"line": float64(42), "column": float64(3)},
				"end":   map[string]any{"line": float64(42), "column": float64(3)},
			},
		},
	}
	canonical, err := precono.CanonicalJSON(expected)
	if err != nil {
		t.Fatalf("canonical expected: %v", err)
	}
	if stdout != canonical+"\n" {
		t.Fatalf("migrate output mismatch:\n got: %s\nwant: %s\n", stdout, canonical+"\n")
	}
	bad := writeTempFile(t, dir, "bad.json", "nope")
	code, _, _ = runCLI(t, "migrate", bad)
	if code != 1 {
		t.Fatalf("migrate invalid: code=%d", code)
	}
	code, _, _ = runCLI(t, "migrate", filepath.Join(dir, "missing"))
	if code != 2 {
		t.Fatalf("migrate missing: code=%d", code)
	}
	code, _, _ = runCLI(t, "migrate")
	if code != 2 {
		t.Fatalf("migrate no args: code=%d", code)
	}
}

func fixDiagnostics(artifactPath, applicability, replacement string) []any {
	return []any{
		map[string]any{
			"schema_version": "0.3.0",
			"code":           "ACME_FIX",
			"severity":       "error",
			"message":        "m",
			"source":         "acme",
			"fix": map[string]any{
				"applicability": applicability,
				"edits": []any{
					map[string]any{
						"location": map[string]any{
							"artifact": artifactPath,
							"range": map[string]any{
								"start": map[string]any{"offset": 0},
								"end":   map[string]any{"offset": 5},
							},
						},
						"replacement": replacement,
					},
				},
			},
		},
	}
}

func TestFixCommand(t *testing.T) {
	dir := t.TempDir()
	artifact := writeTempFile(t, dir, "a.txt", "hello world")

	diagsPath := writeTempFile(t, dir, "diags.json", mustJSON(t, fixDiagnostics(artifact, "safe", "goodbye")))
	code, stdout, stderr := runCLI(t, "fix", diagsPath, artifact)
	if code != 0 {
		t.Fatalf("fix: code=%d stderr=%q", code, stderr)
	}
	value := decodeAny(t, stdout).(map[string]any)
	if value["applied"] != float64(1) || value["skipped"] != float64(0) {
		t.Fatalf("fix counts: %v", value)
	}
	sources := value["sources"].(map[string]any)
	if sources[artifact] != "goodbye world" {
		t.Fatalf("fix sources: %v", sources)
	}
	data, _ := os.ReadFile(artifact)
	if string(data) != "hello world" {
		t.Fatalf("artifact modified without --in-place: %q", string(data))
	}
	if !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("fix output not newline-terminated")
	}

	code, _, _ = runCLI(t, "fix", "--in-place", diagsPath, artifact)
	if code != 0 {
		t.Fatalf("fix --in-place: code=%d", code)
	}
	data, _ = os.ReadFile(artifact)
	if string(data) != "goodbye world" {
		t.Fatalf("artifact not rewritten: %q", string(data))
	}

	// Unsafe fixes require --unsafe.
	artifact2 := writeTempFile(t, dir, "b.txt", "hello world")
	unsafeDiags := writeTempFile(t, dir, "unsafe.json", mustJSON(t, map[string]any{
		"diagnostics": fixDiagnostics(artifact2, "unsafe", "X"),
	}))
	code, stdout, _ = runCLI(t, "fix", unsafeDiags, artifact2)
	if code != 0 {
		t.Fatalf("fix unsafe skipped: code=%d", code)
	}
	value = decodeAny(t, stdout).(map[string]any)
	if value["applied"] != float64(0) || value["skipped"] != float64(1) {
		t.Fatalf("unsafe without flag: %v", value)
	}
	code, stdout, _ = runCLI(t, "fix", "--unsafe", unsafeDiags, artifact2)
	value = decodeAny(t, stdout).(map[string]any)
	if code != 0 || value["applied"] != float64(1) {
		t.Fatalf("fix --unsafe: code=%d value=%v", code, value)
	}

	// Parse errors and usage errors.
	badDiags := writeTempFile(t, dir, "bad.json", "not json")
	code, _, _ = runCLI(t, "fix", badDiags, artifact)
	if code != 1 {
		t.Fatalf("fix invalid JSON: code=%d", code)
	}
	wrongShape := writeTempFile(t, dir, "shape.json", `{"foo":1}`)
	code, _, _ = runCLI(t, "fix", wrongShape, artifact)
	if code != 1 {
		t.Fatalf("fix wrong shape: code=%d", code)
	}
	code, _, _ = runCLI(t, "fix", diagsPath)
	if code != 2 {
		t.Fatalf("fix missing artifact: code=%d", code)
	}
	code, _, _ = runCLI(t, "fix", diagsPath, filepath.Join(dir, "missing.txt"))
	if code != 2 {
		t.Fatalf("fix missing artifact file: code=%d", code)
	}
}

func TestValidateMigrateAgainstTestVectors(t *testing.T) {
	// Exercise the CLI on every migrate vector input and compare to the golden
	// canonical JSON.
	dir := t.TempDir()
	vectorPath := filepath.Join("..", "..", "testsuite", "vectors", "migrate.json")
	data, err := os.ReadFile(vectorPath)
	if err != nil {
		t.Fatalf("read migrate vectors: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse migrate vectors: %v", err)
	}
	cases := doc["cases"].([]any)
	for index, raw := range cases {
		c := raw.(map[string]any)
		inputPath := writeTempFile(t, dir, fmt.Sprintf("migrate-%d.json", index), mustJSON(t, c["input"]))
		code, stdout, stderr := runCLI(t, "migrate", inputPath)
		if code != 0 {
			t.Fatalf("%s: code=%d stderr=%q", c["id"], code, stderr)
		}
		expected, err := precono.CanonicalJSON(c["output"])
		if err != nil {
			t.Fatalf("%s: canonical: %v", c["id"], err)
		}
		if stdout != expected+"\n" {
			t.Fatalf("%s: mismatch\n got: %s\nwant: %s", c["id"], stdout, expected+"\n")
		}
	}
}

func TestValidateFixesAgainstTestVectors(t *testing.T) {
	// Exercise the CLI fix command on every fixes vector.
	dir := t.TempDir()
	vectorPath := filepath.Join("..", "..", "testsuite", "vectors", "fixes.json")
	data, err := os.ReadFile(vectorPath)
	if err != nil {
		t.Fatalf("read fixes vectors: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse fixes vectors: %v", err)
	}
	for index, raw := range doc["cases"].([]any) {
		c := raw.(map[string]any)
		caseDir := filepath.Join(dir, fmt.Sprintf("case-%d", index))
		if err := os.MkdirAll(caseDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		// Artifacts are named "a.txt"/"b.txt" in the vectors; rewrite the
		// diagnostics' artifact names to the CLI paths.
		pathByIdentity := map[string]string{}
		sources := c["sources"].(map[string]any)
		artifactPaths := []string{}
		for _, name := range sortedKeysOf(sources) {
			path := filepath.Join(caseDir, name)
			pathByIdentity[name] = path
			if err := os.WriteFile(path, []byte(sources[name].(string)), 0o644); err != nil {
				t.Fatalf("write artifact: %v", err)
			}
			artifactPaths = append(artifactPaths, path)
		}
		rewritten := rewriteArtifacts(c["diagnostics"], pathByIdentity)
		diagsPath := writeTempFile(t, caseDir, "diags.json", mustJSON(t, rewritten))
		args := []string{"fix"}
		if unsafe, _ := c["unsafe"].(bool); unsafe {
			args = append(args, "--unsafe")
		}
		args = append(args, diagsPath)
		args = append(args, artifactPaths...)
		code, stdout, stderr := runCLI(t, args...)
		if code != 0 {
			t.Fatalf("%s: code=%d stderr=%q", c["id"], code, stderr)
		}
		got := decodeAny(t, stdout).(map[string]any)
		expected := normalizeExpectedFixOutput(c["output"].(map[string]any), pathByIdentity)
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s: fix output mismatch\n got: %v\nwant: %v", c["id"], got, expected)
		}
	}
}

func sortedKeysOf(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	// Stable order: b.txt before a.txt does not matter for the test.
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

func rewriteArtifacts(diagnostics any, paths map[string]string) any {
	items := diagnostics.([]any)
	out := make([]any, len(items))
	for i, raw := range items {
		diagnostic := raw.(map[string]any)
		copyValue := map[string]any{}
		for k, v := range diagnostic {
			copyValue[k] = v
		}
		if fix, ok := diagnostic["fix"].(map[string]any); ok {
			fixCopy := map[string]any{}
			for k, v := range fix {
				fixCopy[k] = v
			}
			edits := fix["edits"].([]any)
			newEdits := make([]any, len(edits))
			for j, rawEdit := range edits {
				edit := rawEdit.(map[string]any)
				editCopy := map[string]any{}
				for k, v := range edit {
					editCopy[k] = v
				}
				location := edit["location"].(map[string]any)
				locationCopy := map[string]any{}
				for k, v := range location {
					locationCopy[k] = v
				}
				if name, ok := locationCopy["artifact"].(string); ok {
					if path, found := paths[name]; found {
						locationCopy["artifact"] = path
					}
				}
				editCopy["location"] = locationCopy
				newEdits[j] = editCopy
			}
			fixCopy["edits"] = newEdits
			copyValue["fix"] = fixCopy
		}
		out[i] = copyValue
	}
	return out
}

func normalizeExpectedFixOutput(output map[string]any, paths map[string]string) map[string]any {
	rawSources := output["sources"].(map[string]any)
	sources := map[string]any{}
	for name, text := range rawSources {
		sources[paths[name]] = text
	}
	return map[string]any{
		"sources": sources,
		"applied": output["applied"],
		"skipped": output["skipped"],
	}
}

func TestContextCommand(t *testing.T) {
	dir := t.TempDir()
	diagnostic := writeTempFile(t, dir, "d.json", validDiagnostic)
	payload := writeTempFile(t, dir, "p.json", `{"diagnostics":[`+validDiagnostic+`]}`)

	code, stdout, stderr := runCLI(t, "context", diagnostic, payload)
	if code != 0 {
		t.Fatalf("context: code=%d stderr=%q", code, stderr)
	}
	want := "precono diagnostics: 2 of 2\n" +
		"- [error] ACME_PARSE_ERROR: Bad token\n" +
		"- [error] ACME_PARSE_ERROR: Bad token\n"
	if stdout != want {
		t.Fatalf("context output = %q, want %q", stdout, want)
	}

	code, stdout, _ = runCLI(t, "context", "--budget", "1", diagnostic)
	if code != 0 || stdout != "precono diagnostics: 0 of 1\n" {
		t.Fatalf("context --budget: code=%d stdout=%q", code, stdout)
	}

	invalid := writeTempFile(t, dir, "invalid.json",
		`{"code":"ACME_PARSE_ERROR","severity":"critical","message":"m","source":"acme"}`)
	code, stdout, _ = runCLI(t, "context", invalid)
	if code != 1 || !strings.Contains(stdout, "/severity [enum]") {
		t.Fatalf("context invalid: code=%d stdout=%q", code, stdout)
	}

	code, _, _ = runCLI(t, "context")
	if code != 2 {
		t.Fatalf("context no files: code=%d", code)
	}
	code, _, _ = runCLI(t, "context", "--budget", "nope", diagnostic)
	if code != 2 {
		t.Fatalf("context bad budget: code=%d", code)
	}
}
