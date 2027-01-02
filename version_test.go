package precono

import (
	"strings"
	"testing"
)

func TestRuntimeVersionSharesEngineMajorMinor(t *testing.T) {
	runtime := strings.Split(Version, ".")
	schema := strings.Split(SchemaVersion, ".")
	if len(runtime) < 2 || len(schema) < 2 || runtime[0] != schema[0] || runtime[1] != schema[1] {
		t.Fatalf("runtime version %s does not share engine major.minor with schema version %s", Version, SchemaVersion)
	}
}
