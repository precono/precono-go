package precono

import (
	"encoding/json"
	"math"
)

// isJSONShaped reports whether value consists solely of the exact types
// encoding/json decodes: nil, bool, string, finite float64, map[string]any and
// []any. Other Go values (typed ints, slices, structs) use the pure engine so
// their validation semantics do not change.
func isJSONShaped(value any) bool {
	switch v := value.(type) {
	case nil, bool, string:
		return true
	case float64:
		return !math.IsNaN(v) && !math.IsInf(v, 0)
	case map[string]any:
		if v == nil {
			return false
		}
		for _, item := range v {
			if !isJSONShaped(item) {
				return false
			}
		}
		return true
	case []any:
		if v == nil {
			return false
		}
		for _, item := range v {
			if !isJSONShaped(item) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func nativeJSONPayload(value any) (string, bool) {
	if !nativeCoreSupported || !isJSONShaped(value) {
		return "", false
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", false
	}
	return string(data), true
}
