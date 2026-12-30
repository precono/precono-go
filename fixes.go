package precono

import (
	"fmt"
	"sort"
	"unicode/utf8"
)

// FixResult is the outcome of applying the fixes carried by diagnostics to
// artifact sources.
type FixResult struct {
	Sources map[string]string
	Applied int
	Skipped int
}

// ToMap converts the fix result to its JSON wire shape.
func (r FixResult) ToMap() map[string]any {
	sources := map[string]any{}
	for artifact, text := range r.Sources {
		sources[artifact] = text
	}
	return map[string]any{
		"sources": sources,
		"applied": r.Applied,
		"skipped": r.Skipped,
	}
}

type acceptedEdit struct {
	start       int
	end         int
	replacement string
}

func editApplicable(applicability string, unsafe bool) bool {
	switch applicability {
	case "safe":
		return true
	case "unsafe":
		return unsafe
	default:
		return false
	}
}

func offsetBounds(rng map[string]any, text string) (int, int, bool) {
	if rng == nil {
		return 0, 0, false
	}
	startPos, ok := rng["start"].(map[string]any)
	if !ok {
		return 0, 0, false
	}
	endPos, ok := rng["end"].(map[string]any)
	if !ok {
		return 0, 0, false
	}
	startOffset, okStart := intValue(startPos["offset"])
	endOffset, okEnd := intValue(endPos["offset"])
	if !okStart || !okEnd {
		return 0, 0, false
	}
	length := utf8.RuneCountInString(text)
	if startOffset < 0 || endOffset < startOffset || endOffset > length {
		return 0, 0, false
	}
	return startOffset, endOffset, true
}

func editConflicts(accepted []acceptedEdit, start, end int) bool {
	for _, other := range accepted {
		if (start < other.end && other.start < end) || start == other.start {
			return true
		}
	}
	return false
}

func applyEdits(text string, edits []acceptedEdit) string {
	if len(edits) == 0 {
		return text
	}
	ordered := make([]acceptedEdit, len(edits))
	copy(ordered, edits)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].start < ordered[j].start })

	runes := []rune(text)
	var out []rune
	cursor := 0
	for _, edit := range ordered {
		if edit.start > cursor {
			out = append(out, runes[cursor:edit.start]...)
		}
		out = append(out, []rune(edit.replacement)...)
		cursor = edit.end
	}
	if cursor < len(runes) {
		out = append(out, runes[cursor:]...)
	}
	return string(out)
}

// ApplyFixes applies the machine-applicable fixes carried by diagnostics to
// sources. Diagnostics are processed in array order and each fix's edits in
// order. Offsets count Unicode scalar values; conflicting edits are skipped.
func ApplyFixes(sources map[string]string, diagnostics any, unsafe ...bool) (*FixResult, error) {
	unsafeFlag := false
	if len(unsafe) > 0 {
		unsafeFlag = unsafe[0]
	}
	sourceTexts := map[string]string{}
	for artifact, text := range sources {
		sourceTexts[artifact] = text
	}
	accepted := map[string][]acceptedEdit{}
	applied := 0
	skipped := 0

	items, err := asDiagnosticList(diagnostics)
	if err != nil {
		return nil, err
	}
	for _, diagnostic := range items {
		fix := diagnostic.Fix
		if fix == nil {
			continue
		}
		edits, ok := fix["edits"].([]any)
		if !ok || len(edits) == 0 {
			continue
		}
		applicability, _ := mapString(fix, "applicability")
		for _, rawEdit := range edits {
			edit, _ := rawEdit.(map[string]any)
			if edit == nil {
				edit = map[string]any{}
			}
			if !editApplicable(applicability, unsafeFlag) {
				skipped++
				continue
			}
			location, _ := edit["location"].(map[string]any)
			if location == nil {
				skipped++
				continue
			}
			artifact, okArtifact := mapString(location, "artifact")
			if !okArtifact {
				skipped++
				continue
			}
			text, exists := sourceTexts[artifact]
			if !exists {
				skipped++
				continue
			}
			rng, _ := location["range"].(map[string]any)
			start, end, okBounds := offsetBounds(rng, text)
			if !okBounds {
				skipped++
				continue
			}
			if editConflicts(accepted[artifact], start, end) {
				skipped++
				continue
			}
			replacement := ""
			if v, present := edit["replacement"]; present && v != nil {
				if s, ok := v.(string); ok {
					replacement = s
				} else {
					replacement = fmt.Sprint(v)
				}
			}
			accepted[artifact] = append(accepted[artifact], acceptedEdit{
				start:       start,
				end:         end,
				replacement: replacement,
			})
			applied++
		}
	}

	resultSources := map[string]string{}
	for artifact, text := range sourceTexts {
		resultSources[artifact] = applyEdits(text, accepted[artifact])
	}
	return &FixResult{Sources: resultSources, Applied: applied, Skipped: skipped}, nil
}
