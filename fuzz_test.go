package precono

import (
	"encoding/json"
	"testing"
)

func FuzzValidate(f *testing.F) {
	f.Add([]byte(`{"code":"ACME_PARSE_ERROR","severity":"error","message":"m","source":"acme"}`))
	f.Add([]byte(`{"schema_version":"0.3.0","diagnostics":[{"code":"ACME_PARSE_ERROR","severity":"error","message":"m","source":"acme"}]}`))
	f.Add([]byte(`{"profile":"example","profile_version":"0.1.0","source":"example","schema_version":"0.3.0"}`))
	f.Add([]byte(`{"schema_version":"0.3.0","rules":[{"selector":"severity>=error","action":"drop"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		var value any
		if err := json.Unmarshal(data, &value); err != nil {
			return
		}
		targets := []string{
			"diagnostic", "location", "channel", "log_event", "diagnostics",
			"provenance", "stream_envelope", "policy", "profile",
		}
		for _, target := range targets {
			_ = Validate(target, value)
		}
		_ = ValidateProfile(value)
		_ = ValidateWithRegistry("diagnostic", value, []map[string]any{}, true)
		if _, err := CanonicalJSON(value); err != nil {
			t.Fatalf("CanonicalJSON rejected valid JSON: %v", err)
		}
	})
}
