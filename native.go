//go:build cgo && ((darwin && (amd64 || arm64)) || (linux && (amd64 || arm64)) || (windows && amd64))

package precono

/*
#cgo CFLAGS: -I${SRCDIR}/native/include
#cgo darwin,arm64 LDFLAGS: ${SRCDIR}/native/lib/darwin_arm64/libprecono_ffi.a
#cgo darwin,amd64 LDFLAGS: ${SRCDIR}/native/lib/darwin_amd64/libprecono_ffi.a
#cgo linux,amd64 LDFLAGS: ${SRCDIR}/native/lib/linux_amd64/libprecono_ffi.a -lm -ldl -lpthread -lrt -lutil -lgcc_s
#cgo linux,arm64 LDFLAGS: ${SRCDIR}/native/lib/linux_arm64/libprecono_ffi.a -lm -ldl -lpthread -lrt -lutil -lgcc_s
#cgo windows,amd64 LDFLAGS: ${SRCDIR}/native/lib/windows_amd64/libprecono_ffi.a -lws2_32 -luserenv -lbcrypt -lntdll -lole32 -ladvapi32

#include <stdlib.h>
#include "precono.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"unsafe"
)

const nativeCoreSupported = true

func nativeEnvelope(ptr *C.char) (json.RawMessage, error) {
	if ptr == nil {
		return nil, errors.New("precono native core returned a null pointer")
	}
	text := C.GoString(ptr)
	C.precono_string_free(ptr)
	var envelope struct {
		Ok     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		return nil, err
	}
	if !envelope.Ok {
		if envelope.Error == "" {
			envelope.Error = "precono native core error"
		}
		return nil, errors.New(envelope.Error)
	}
	return envelope.Result, nil
}

func nativeCoreSchemaVersion() (string, bool) {
	result, err := nativeEnvelope(C.precono_schema_version())
	if err != nil {
		return "", false
	}
	var version string
	if err := json.Unmarshal(result, &version); err != nil {
		return "", false
	}
	return version, true
}

func nativeValidate(target, inputJSON string) ([]ValidationError, bool) {
	cTarget := C.CString(target)
	defer C.free(unsafe.Pointer(cTarget))
	cInput := C.CString(inputJSON)
	defer C.free(unsafe.Pointer(cInput))
	result, err := nativeEnvelope(C.precono_validate(cTarget, cInput))
	if err != nil {
		return nil, false
	}
	var errs []ValidationError
	if err := json.Unmarshal(result, &errs); err != nil {
		return nil, false
	}
	if len(errs) == 0 {
		return nil, true
	}
	return errs, true
}

func nativeValidateProfile(inputJSON string) ([]ValidationError, bool) {
	cInput := C.CString(inputJSON)
	defer C.free(unsafe.Pointer(cInput))
	result, err := nativeEnvelope(C.precono_validate_profile(cInput))
	if err != nil {
		return nil, false
	}
	var errs []ValidationError
	if err := json.Unmarshal(result, &errs); err != nil {
		return nil, false
	}
	if len(errs) == 0 {
		return nil, true
	}
	return errs, true
}

func nativeValidateWithRegistry(target, inputJSON, profilesJSON string, strict bool) ([]ValidationError, bool) {
	cTarget := C.CString(target)
	defer C.free(unsafe.Pointer(cTarget))
	cInput := C.CString(inputJSON)
	defer C.free(unsafe.Pointer(cInput))
	cProfiles := C.CString(profilesJSON)
	defer C.free(unsafe.Pointer(cProfiles))
	cStrict := C.uchar(0)
	if strict {
		cStrict = 1
	}
	result, err := nativeEnvelope(C.precono_validate_with_registry(cTarget, cInput, cProfiles, cStrict))
	if err != nil {
		return nil, false
	}
	var errs []ValidationError
	if err := json.Unmarshal(result, &errs); err != nil {
		return nil, false
	}
	if len(errs) == 0 {
		return nil, true
	}
	return errs, true
}

func nativeCanonicalJSON(inputJSON string) (string, bool) {
	cInput := C.CString(inputJSON)
	defer C.free(unsafe.Pointer(cInput))
	result, err := nativeEnvelope(C.precono_canonical_json(cInput))
	if err != nil {
		return "", false
	}
	var text string
	if err := json.Unmarshal(result, &text); err != nil {
		return "", false
	}
	return text, true
}

// normalizeNativeJSON converts the Go values accepted by CanonicalJSON into
// their JSON equivalents, preserving the pure engine's float64 semantics.
func normalizeNativeJSON(value any) (any, bool) {
	if value == nil {
		return nil, true
	}
	if carrier, ok := value.(mapCarrier); ok {
		return normalizeNativeJSON(carrier.ToMap())
	}
	switch v := value.(type) {
	case bool, string:
		return v, true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, false
		}
		return v, true
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		return f, true
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		return f, true
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			normalized, ok := normalizeNativeJSON(item)
			if !ok {
				return nil, false
			}
			out[key] = normalized
		}
		return out, true
	case []any:
		out := make([]any, len(v))
		for index, item := range v {
			normalized, ok := normalizeNativeJSON(item)
			if !ok {
				return nil, false
			}
			out[index] = normalized
		}
		return out, true
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			return nil, true
		}
		return normalizeNativeJSON(rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for index := 0; index < rv.Len(); index++ {
			normalized, ok := normalizeNativeJSON(rv.Index(index).Interface())
			if !ok {
				return nil, false
			}
			out[index] = normalized
		}
		return out, true
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return nil, false
		}
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			normalized, ok := normalizeNativeJSON(iter.Value().Interface())
			if !ok {
				return nil, false
			}
			out[iter.Key().String()] = normalized
		}
		return out, true
	default:
		return nil, false
	}
}

func nativeCanonicalValue(value any) (string, bool) {
	normalized, ok := normalizeNativeJSON(value)
	if !ok {
		return "", false
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return "", false
	}
	return nativeCanonicalJSON(string(data))
}
