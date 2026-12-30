package precono

import "testing"

func TestFromSarifEmptyInputs(t *testing.T) {
	for _, input := range []any{nil, []any{}, map[string]any{}, []any{nil, "not a log", map[string]any{}}} {
		got := FromSarif(input)
		if got["schema_version"] != SchemaVersion {
			t.Fatalf("schema_version = %v, want %s", got["schema_version"], SchemaVersion)
		}
		diagnostics, ok := got["diagnostics"].([]any)
		if !ok {
			t.Fatalf("diagnostics has type %T, want []any", got["diagnostics"])
		}
		if len(diagnostics) != 0 {
			t.Fatalf("diagnostics = %v, want empty", diagnostics)
		}
	}
}

func TestFromSarifOutputValidates(t *testing.T) {
	input := map[string]any{
		"runs": []any{
			map[string]any{
				"tool": map[string]any{
					"driver": map[string]any{"name": "ESLint"},
				},
				"results": []any{
					map[string]any{
						"ruleId": "no-unused-vars",
						"level":  "error",
						"message": map[string]any{
							"text": "Unused variable \"x\".",
						},
					},
				},
			},
		},
	}
	got := FromSarif(input)
	if errs := Validate("diagnostics", got); len(errs) != 0 {
		t.Fatalf("output failed diagnostics validation: %v", errs)
	}
}

func TestNormalizeIdentifier(t *testing.T) {
	cases := []struct {
		raw   string
		lower bool
		want  string
	}{
		{"C/C++ Tidy", true, "c_c_tidy"},
		{"2to3", true, "sarif_2to3"},
		{"", true, "sarif"},
		{"My.Rule", false, "MY_RULE"},
		{"123check", false, "SARIF_123CHECK"},
		{"", false, "SARIF_UNKNOWN"},
		{"__", false, "SARIF_UNKNOWN"},
	}
	for _, tc := range cases {
		if got := normalizeIdentifier(tc.raw, tc.lower); got != tc.want {
			t.Fatalf("normalizeIdentifier(%q, %v) = %q, want %q", tc.raw, tc.lower, got, tc.want)
		}
	}
}
