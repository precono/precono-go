package precono

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// CanonicalJSON returns the RFC 8785 JSON Canonicalization Scheme (JCS) text
// for value. Object keys are sorted by UTF-16 code units, numbers are
// formatted with ECMAScript Number::toString semantics and every number is
// treated as an IEEE 754 double, and strings use minimal JSON escaping.
func CanonicalJSON(value any) (string, error) {
	if text, ok := nativeCanonicalValue(value); ok {
		return text, nil
	}
	var b strings.Builder
	if err := writeCanonical(&b, value); err != nil {
		return "", err
	}
	return b.String(), nil
}

func writeCanonical(b *strings.Builder, value any) error {
	if value == nil {
		b.WriteString("null")
		return nil
	}
	switch v := value.(type) {
	case bool:
		if v {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return nil
	case string:
		writeCanonicalString(b, v)
		return nil
	case float64:
		return writeCanonicalNumber(b, v)
	case float32:
		return writeCanonicalNumber(b, float64(v))
	case int:
		return writeCanonicalNumber(b, float64(v))
	case int8:
		return writeCanonicalNumber(b, float64(v))
	case int16:
		return writeCanonicalNumber(b, float64(v))
	case int32:
		return writeCanonicalNumber(b, float64(v))
	case int64:
		return writeCanonicalNumber(b, float64(v))
	case uint:
		return writeCanonicalNumber(b, float64(v))
	case uint8:
		return writeCanonicalNumber(b, float64(v))
	case uint16:
		return writeCanonicalNumber(b, float64(v))
	case uint32:
		return writeCanonicalNumber(b, float64(v))
	case uint64:
		return writeCanonicalNumber(b, float64(v))
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return fmt.Errorf("precono: invalid JSON number %q", v)
		}
		return writeCanonicalNumber(b, f)
	case map[string]any:
		return writeCanonicalObject(b, v)
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, item); err != nil {
				return err
			}
		}
		b.WriteByte(']')
		return nil
	}
	if carrier, ok := value.(mapCarrier); ok {
		return writeCanonical(b, carrier.ToMap())
	}

	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			b.WriteString("null")
			return nil
		}
		return writeCanonical(b, rv.Elem().Interface())
	case reflect.Slice, reflect.Array:
		b.WriteByte('[')
		for i := 0; i < rv.Len(); i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, rv.Index(i).Interface()); err != nil {
				return err
			}
		}
		b.WriteByte(']')
		return nil
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("precono: JSON object keys must be strings, got %s", rv.Type().Key())
		}
		return writeCanonicalReflectMap(b, rv)
	default:
		return fmt.Errorf("precono: unsupported JSON value of type %T", value)
	}
}

func writeCanonicalReflectMap(b *strings.Builder, rv reflect.Value) error {
	keys := make([]string, 0, rv.Len())
	for _, key := range rv.MapKeys() {
		keys = append(keys, key.String())
	}
	sort.Slice(keys, func(i, j int) bool { return lessUTF16(keys[i], keys[j]) })
	b.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		writeCanonicalString(b, key)
		b.WriteByte(':')
		item := rv.MapIndex(reflect.ValueOf(key).Convert(rv.Type().Key()))
		if err := writeCanonical(b, item.Interface()); err != nil {
			return err
		}
	}
	b.WriteByte('}')
	return nil
}

func writeCanonicalObject(b *strings.Builder, m map[string]any) error {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return lessUTF16(keys[i], keys[j]) })
	b.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		writeCanonicalString(b, key)
		b.WriteByte(':')
		if err := writeCanonical(b, m[key]); err != nil {
			return err
		}
	}
	b.WriteByte('}')
	return nil
}

// lessUTF16 orders strings by their UTF-16 code units as required by JCS.
func lessUTF16(a, b string) bool {
	ua := utf16.Encode([]rune(a))
	ub := utf16.Encode([]rune(b))
	n := len(ua)
	if len(ub) < n {
		n = len(ub)
	}
	for i := 0; i < n; i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}

const hexDigits = "0123456789abcdef"

func writeCanonicalString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte(hexDigits[(r>>4)&0xf])
				b.WriteByte(hexDigits[r&0xf])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// writeCanonicalNumber formats a finite float64 using ECMAScript
// Number::toString(10) semantics, as required by RFC 8785.
func writeCanonicalNumber(b *strings.Builder, value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("precono: JCS does not allow NaN or Infinity")
	}
	if value == 0 {
		b.WriteByte('0')
		return nil
	}
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	// strconv's shortest representation gives the minimal digit sequence;
	// e10 places the decimal point so that value = digits * 10^e10.
	text := strconv.FormatFloat(value, 'e', -1, 64)
	mantissa, expPart, _ := strings.Cut(text, "e")
	exponent, err := strconv.Atoi(expPart)
	if err != nil {
		return fmt.Errorf("precono: cannot format number: %v", err)
	}
	intPart, fracPart := mantissa, ""
	if idx := strings.IndexByte(mantissa, '.'); idx >= 0 {
		intPart, fracPart = mantissa[:idx], mantissa[idx+1:]
	}
	digits := strings.TrimLeft(intPart+fracPart, "0")
	e10 := exponent - len(fracPart)
	trimmed := strings.TrimRight(digits, "0")
	e10 += len(digits) - len(trimmed)
	if trimmed == "" {
		trimmed = "0"
	}
	digits = trimmed

	k := len(digits)
	n := e10 + k

	b.WriteString(sign)
	switch {
	case k <= n && n <= 21:
		b.WriteString(digits)
		for i := 0; i < n-k; i++ {
			b.WriteByte('0')
		}
	case 0 < n && n <= 21:
		b.WriteString(digits[:n])
		b.WriteByte('.')
		b.WriteString(digits[n:])
	case -6 < n && n <= 0:
		b.WriteString("0.")
		for i := 0; i < -n; i++ {
			b.WriteByte('0')
		}
		b.WriteString(digits)
	default:
		e := n - 1
		expSign := "+"
		if e < 0 {
			expSign = "-"
			e = -e
		}
		if k == 1 {
			b.WriteString(digits)
		} else {
			b.WriteString(digits[:1])
			b.WriteByte('.')
			b.WriteString(digits[1:])
		}
		b.WriteByte('e')
		b.WriteString(expSign)
		b.WriteString(strconv.Itoa(e))
	}
	return nil
}
