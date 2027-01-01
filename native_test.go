package precono

import "testing"

func TestNativeCore(t *testing.T) {
	if !nativeCoreSupported {
		t.Skip("native Rust core is not available for this platform or build")
	}
	version, ok := nativeCoreSchemaVersion()
	if !ok || version != SchemaVersion {
		t.Fatalf("native core schema version = %q (ok=%v), want %s", version, ok, SchemaVersion)
	}
	diagnostic := map[string]any{
		"code":     "ACME_PARSE_ERROR",
		"severity": "error",
		"message":  "m",
		"source":   "acme",
	}
	payload, ok := nativeJSONPayload(diagnostic)
	if !ok {
		t.Fatalf("diagnostic is not JSON-shaped")
	}
	errs, ok := nativeValidate("diagnostic", payload)
	if !ok || len(errs) != 0 {
		t.Fatalf("native validate = %v (ok=%v)", errs, ok)
	}
	canonical, ok := nativeCanonicalValue(map[string]any{"b": 6e86, "a": 1})
	if !ok || canonical != `{"a":1,"b":6e+86}` {
		t.Fatalf("native canonical = %q (ok=%v)", canonical, ok)
	}
}
