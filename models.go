package precono

import (
	"encoding/json"
)

func keySet(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, key := range keys {
		out[key] = true
	}
	return out
}

func collectUnmapped(payload map[string]any, known map[string]bool) map[string]any {
	unmapped := map[string]any{}
	for key, value := range payload {
		if !known[key] {
			unmapped[key] = deepCopy(value)
		}
	}
	if explicit, ok := payload["unmapped"].(map[string]any); ok {
		for key, value := range explicit {
			unmapped[key] = deepCopy(value)
		}
	}
	return unmapped
}

func writeUnmapped(out map[string]any, unmapped map[string]any, known map[string]bool) {
	for key, value := range unmapped {
		if !known[key] {
			out[key] = deepCopy(value)
		}
	}
}

func decodeJSONObject(data []byte) (map[string]any, error) {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
	return obj, nil
}

// ---- Position ---------------------------------------------------------------

var positionKnownKeys = keySet("offset", "line", "column")

// Position is a point in an artifact's text: a 0-based Unicode scalar-value
// offset, or 1-based line/column coordinates, at least one of which is present.
type Position struct {
	Offset   *int
	Line     *int
	Column   *int
	Unmapped map[string]any
}

func validatePositionProbe(payload map[string]any) []ValidationError {
	probe := map[string]any{
		"range": map[string]any{
			"start": payload,
			"end":   map[string]any{"offset": float64(0)},
		},
	}
	var out []ValidationError
	for _, err := range Validate("location", probe) {
		pointer := err.Pointer
		if len(pointer) >= len("/range/start") && pointer[:len("/range/start")] == "/range/start" {
			pointer = pointer[len("/range/start"):]
		}
		out = append(out, ValidationError{Pointer: pointer, Keyword: err.Keyword, Message: err.Message})
	}
	return out
}

// PositionFromMap validates and builds a Position from a JSON-shaped map.
func PositionFromMap(data map[string]any) (*Position, error) {
	if errs := validatePositionProbe(data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	p := &Position{Unmapped: collectUnmapped(data, positionKnownKeys)}
	if _, ok := data["offset"]; ok {
		if v, ok := intValue(data["offset"]); ok {
			p.Offset = &v
		}
	}
	if _, ok := data["line"]; ok {
		if v, ok := intValue(data["line"]); ok {
			p.Line = &v
		}
	}
	if _, ok := data["column"]; ok {
		if v, ok := intValue(data["column"]); ok {
			p.Column = &v
		}
	}
	return p, nil
}

// ParsePosition parses a JSON position object.
func ParsePosition(data []byte) (*Position, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return PositionFromMap(obj)
}

// ToMap converts the position to its JSON wire shape.
func (p Position) ToMap() map[string]any {
	out := map[string]any{}
	if p.Offset != nil {
		out["offset"] = *p.Offset
	}
	if p.Line != nil {
		out["line"] = *p.Line
	}
	if p.Column != nil {
		out["column"] = *p.Column
	}
	writeUnmapped(out, p.Unmapped, positionKnownKeys)
	return out
}

// ---- Range ------------------------------------------------------------------

var rangeKnownKeys = keySet("start", "end")

// Range is a half-open range between two positions: start inclusive, end
// exclusive.
type Range struct {
	Start    *Position
	End      *Position
	Unmapped map[string]any
}

func validateRangeProbe(payload map[string]any) []ValidationError {
	probe := map[string]any{"range": payload}
	var out []ValidationError
	for _, err := range Validate("location", probe) {
		pointer := err.Pointer
		if len(pointer) >= len("/range") && pointer[:len("/range")] == "/range" {
			pointer = pointer[len("/range"):]
		}
		out = append(out, ValidationError{Pointer: pointer, Keyword: err.Keyword, Message: err.Message})
	}
	return out
}

// RangeFromMap validates and builds a Range from a JSON-shaped map.
func RangeFromMap(data map[string]any) (*Range, error) {
	if errs := validateRangeProbe(data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	startMap, _ := data["start"].(map[string]any)
	endMap, _ := data["end"].(map[string]any)
	start, err := PositionFromMap(startMap)
	if err != nil {
		return nil, err
	}
	end, err := PositionFromMap(endMap)
	if err != nil {
		return nil, err
	}
	return &Range{Start: start, End: end, Unmapped: collectUnmapped(data, rangeKnownKeys)}, nil
}

// ParseRange parses a JSON range object.
func ParseRange(data []byte) (*Range, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return RangeFromMap(obj)
}

// ToMap converts the range to its JSON wire shape.
func (r Range) ToMap() map[string]any {
	out := map[string]any{}
	if r.Start != nil {
		out["start"] = r.Start.ToMap()
	}
	if r.End != nil {
		out["end"] = r.End.ToMap()
	}
	writeUnmapped(out, r.Unmapped, rangeKnownKeys)
	return out
}

// ---- RelatedDiagnostic ------------------------------------------------------

var relatedKnownKeys = keySet("code", "message", "location")

// RelatedDiagnostic is a diagnostic related to another diagnostic.
type RelatedDiagnostic struct {
	Code     string
	Message  *string
	Location *Location
	Unmapped map[string]any
}

// RelatedDiagnosticFromMap validates and builds a RelatedDiagnostic.
func RelatedDiagnosticFromMap(data map[string]any) (*RelatedDiagnostic, error) {
	probe := map[string]any{
		"code":     "PRECONO_RELATED_CHECK",
		"severity": "error",
		"message":  "related diagnostic validation probe",
		"source":   "precono",
		"related":  []any{data},
	}
	var errs []ValidationError
	for _, err := range Validate("diagnostic", probe) {
		pointer := err.Pointer
		if len(pointer) >= len("/related/0") && pointer[:len("/related/0")] == "/related/0" {
			pointer = pointer[len("/related/0"):]
		}
		errs = append(errs, ValidationError{Pointer: pointer, Keyword: err.Keyword, Message: err.Message})
	}
	if len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	rd := &RelatedDiagnostic{Unmapped: collectUnmapped(data, relatedKnownKeys)}
	rd.Code, _ = mapString(data, "code")
	if msg, ok := mapString(data, "message"); ok {
		rd.Message = &msg
	}
	if loc, ok := mapMap(data, "location"); ok {
		location, err := LocationFromMap(loc)
		if err != nil {
			return nil, err
		}
		rd.Location = location
	}
	return rd, nil
}

// ToMap converts the related diagnostic to its JSON wire shape.
func (rd RelatedDiagnostic) ToMap() map[string]any {
	out := map[string]any{"code": rd.Code}
	if rd.Message != nil {
		out["message"] = *rd.Message
	}
	if rd.Location != nil {
		out["location"] = rd.Location.ToMap()
	}
	writeUnmapped(out, rd.Unmapped, relatedKnownKeys)
	return out
}

// ---- Location ---------------------------------------------------------------

var locationKnownKeys = keySet(
	"artifact", "range", "pointer", "pointer_scheme", "symbol", "context",
	"@context", "@type", "@id", "unmapped",
)

// Location is an abstract, platform-neutral locator for a diagnostic or event.
type Location struct {
	Artifact      *string
	Range         *Range
	Pointer       *string
	PointerScheme *string
	Symbol        *string
	Context       *string
	JSONLDContext any
	JSONLDType    any
	JSONLDID      *string
	Unmapped      map[string]any
}

// LocationFromMap validates and builds a Location from a JSON-shaped map.
func LocationFromMap(data map[string]any) (*Location, error) {
	if errs := Validate("location", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	loc := &Location{Unmapped: collectUnmapped(data, locationKnownKeys)}
	if v, ok := mapString(data, "artifact"); ok {
		loc.Artifact = &v
	}
	if rng, ok := mapMap(data, "range"); ok {
		r, err := RangeFromMap(rng)
		if err != nil {
			return nil, err
		}
		loc.Range = r
	}
	if v, ok := mapString(data, "pointer"); ok {
		loc.Pointer = &v
	}
	if v, ok := mapString(data, "pointer_scheme"); ok {
		loc.PointerScheme = &v
	}
	if v, ok := mapString(data, "symbol"); ok {
		loc.Symbol = &v
	}
	if v, ok := mapString(data, "context"); ok {
		loc.Context = &v
	}
	if v, present := data["@context"]; present {
		loc.JSONLDContext = deepCopy(v)
	}
	if v, present := data["@type"]; present {
		loc.JSONLDType = deepCopy(v)
	}
	if v, ok := mapString(data, "@id"); ok {
		loc.JSONLDID = &v
	}
	return loc, nil
}

// ParseLocation parses a JSON location object.
func ParseLocation(data []byte) (*Location, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return LocationFromMap(obj)
}

// ToMap converts the location to its JSON wire shape.
func (l Location) ToMap() map[string]any {
	out := map[string]any{}
	if l.Artifact != nil {
		out["artifact"] = *l.Artifact
	}
	if l.Range != nil {
		out["range"] = l.Range.ToMap()
	}
	if l.Pointer != nil {
		out["pointer"] = *l.Pointer
	}
	if l.PointerScheme != nil {
		out["pointer_scheme"] = *l.PointerScheme
	}
	if l.Symbol != nil {
		out["symbol"] = *l.Symbol
	}
	if l.Context != nil {
		out["context"] = *l.Context
	}
	if l.JSONLDContext != nil {
		out["@context"] = deepCopy(l.JSONLDContext)
	}
	if l.JSONLDType != nil {
		out["@type"] = deepCopy(l.JSONLDType)
	}
	if l.JSONLDID != nil {
		out["@id"] = *l.JSONLDID
	}
	writeUnmapped(out, l.Unmapped, locationKnownKeys)
	return out
}

// ---- Diagnostic -------------------------------------------------------------

var diagnosticKnownKeys = keySet(
	"schema_version", "code", "severity", "message", "source", "status",
	"classification", "location", "notes", "related", "fix", "correlation_id",
	"metadata", "@context", "@type", "@id", "unmapped",
)

// Diagnostic is a single diagnostic message (error, warning, info or hint).
type Diagnostic struct {
	SchemaVersion  string
	Code           string
	Severity       string
	Message        string
	Source         string
	Status         *string
	Classification *string
	Location       *Location
	Notes          []string
	Related        []*RelatedDiagnostic
	Fix            map[string]any
	CorrelationID  *string
	Metadata       map[string]any
	JSONLDContext  any
	JSONLDType     any
	JSONLDID       *string
	Unmapped       map[string]any
}

// DiagnosticFromMap validates and builds a Diagnostic from a JSON-shaped map.
func DiagnosticFromMap(data map[string]any) (*Diagnostic, error) {
	if errs := Validate("diagnostic", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	d := &Diagnostic{Unmapped: collectUnmapped(data, diagnosticKnownKeys)}
	d.SchemaVersion = SchemaVersion
	if v, ok := mapString(data, "schema_version"); ok {
		d.SchemaVersion = v
	}
	d.Code, _ = mapString(data, "code")
	d.Severity, _ = mapString(data, "severity")
	d.Message, _ = mapString(data, "message")
	d.Source, _ = mapString(data, "source")
	if v, ok := mapString(data, "status"); ok {
		d.Status = &v
	}
	if v, ok := mapString(data, "classification"); ok {
		d.Classification = &v
	}
	if locMap, ok := mapMap(data, "location"); ok {
		loc, err := LocationFromMap(locMap)
		if err != nil {
			return nil, err
		}
		d.Location = loc
	}
	if notes, ok := mapSlice(data, "notes"); ok {
		d.Notes = make([]string, 0, len(notes))
		for _, item := range notes {
			if s, ok := item.(string); ok {
				d.Notes = append(d.Notes, s)
			}
		}
	}
	if related, ok := mapSlice(data, "related"); ok {
		d.Related = make([]*RelatedDiagnostic, 0, len(related))
		for _, item := range related {
			itemMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			rd, err := RelatedDiagnosticFromMap(itemMap)
			if err != nil {
				return nil, err
			}
			d.Related = append(d.Related, rd)
		}
	}
	if fix, ok := mapMap(data, "fix"); ok {
		d.Fix = copyMap(fix)
	}
	if v, ok := mapString(data, "correlation_id"); ok {
		d.CorrelationID = &v
	}
	if meta, ok := mapMap(data, "metadata"); ok {
		d.Metadata = copyMap(meta)
	}
	if v, present := data["@context"]; present {
		d.JSONLDContext = deepCopy(v)
	}
	if v, present := data["@type"]; present {
		d.JSONLDType = deepCopy(v)
	}
	if v, ok := mapString(data, "@id"); ok {
		d.JSONLDID = &v
	}
	return d, nil
}

// ParseDiagnostic parses a JSON diagnostic object.
func ParseDiagnostic(data []byte) (*Diagnostic, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return DiagnosticFromMap(obj)
}

// ToMap converts the diagnostic to its JSON wire shape.
func (d Diagnostic) ToMap() map[string]any {
	schemaVersion := d.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	out := map[string]any{
		"schema_version": schemaVersion,
		"code":           d.Code,
		"severity":       d.Severity,
		"message":        d.Message,
		"source":         d.Source,
	}
	if d.Status != nil {
		out["status"] = *d.Status
	}
	if d.Classification != nil {
		out["classification"] = *d.Classification
	}
	if d.Location != nil {
		out["location"] = d.Location.ToMap()
	}
	if d.Notes != nil {
		notes := make([]any, len(d.Notes))
		for i, note := range d.Notes {
			notes[i] = note
		}
		out["notes"] = notes
	}
	if d.Related != nil {
		related := make([]any, len(d.Related))
		for i, item := range d.Related {
			related[i] = item.ToMap()
		}
		out["related"] = related
	}
	if d.Fix != nil {
		out["fix"] = copyMap(d.Fix)
	}
	if d.CorrelationID != nil {
		out["correlation_id"] = *d.CorrelationID
	}
	if d.Metadata != nil {
		out["metadata"] = copyMap(d.Metadata)
	}
	if d.JSONLDContext != nil {
		out["@context"] = deepCopy(d.JSONLDContext)
	}
	if d.JSONLDType != nil {
		out["@type"] = deepCopy(d.JSONLDType)
	}
	if d.JSONLDID != nil {
		out["@id"] = *d.JSONLDID
	}
	writeUnmapped(out, d.Unmapped, diagnosticKnownKeys)
	return out
}

// ---- Channel ----------------------------------------------------------------

var channelKnownKeys = keySet(
	"schema_version", "name", "level", "source", "description", "classification",
	"@context", "@type", "@id", "unmapped",
)

// Channel is a declared logging/telemetry channel.
type Channel struct {
	SchemaVersion  string
	Name           string
	Level          string
	Source         string
	Description    *string
	Classification *string
	JSONLDContext  any
	JSONLDType     any
	JSONLDID       *string
	Unmapped       map[string]any
}

// ChannelFromMap validates and builds a Channel from a JSON-shaped map.
func ChannelFromMap(data map[string]any) (*Channel, error) {
	if errs := Validate("channel", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	c := &Channel{Unmapped: collectUnmapped(data, channelKnownKeys)}
	c.SchemaVersion = SchemaVersion
	if v, ok := mapString(data, "schema_version"); ok {
		c.SchemaVersion = v
	}
	c.Name, _ = mapString(data, "name")
	c.Level, _ = mapString(data, "level")
	c.Source, _ = mapString(data, "source")
	if v, ok := mapString(data, "description"); ok {
		c.Description = &v
	}
	if v, ok := mapString(data, "classification"); ok {
		c.Classification = &v
	}
	if v, present := data["@context"]; present {
		c.JSONLDContext = deepCopy(v)
	}
	if v, present := data["@type"]; present {
		c.JSONLDType = deepCopy(v)
	}
	if v, ok := mapString(data, "@id"); ok {
		c.JSONLDID = &v
	}
	return c, nil
}

// ParseChannel parses a JSON channel object.
func ParseChannel(data []byte) (*Channel, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return ChannelFromMap(obj)
}

// ToMap converts the channel to its JSON wire shape.
func (c Channel) ToMap() map[string]any {
	schemaVersion := c.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	out := map[string]any{
		"schema_version": schemaVersion,
		"name":           c.Name,
		"level":          c.Level,
		"source":         c.Source,
	}
	if c.Description != nil {
		out["description"] = *c.Description
	}
	if c.Classification != nil {
		out["classification"] = *c.Classification
	}
	if c.JSONLDContext != nil {
		out["@context"] = deepCopy(c.JSONLDContext)
	}
	if c.JSONLDType != nil {
		out["@type"] = deepCopy(c.JSONLDType)
	}
	if c.JSONLDID != nil {
		out["@id"] = *c.JSONLDID
	}
	writeUnmapped(out, c.Unmapped, channelKnownKeys)
	return out
}

// ---- LogEvent ---------------------------------------------------------------

var logEventKnownKeys = keySet(
	"schema_version", "timestamp", "channel", "level", "message", "attributes",
	"correlation_id", "classification", "@context", "@type", "@id", "unmapped",
)

// LogEvent is a telemetry event emitted on a Precono channel.
type LogEvent struct {
	SchemaVersion  string
	Timestamp      string
	Channel        string
	Level          string
	Message        *string
	Attributes     map[string]any
	CorrelationID  *string
	Classification *string
	JSONLDContext  any
	JSONLDType     any
	JSONLDID       *string
	Unmapped       map[string]any
}

// LogEventFromMap validates and builds a LogEvent from a JSON-shaped map.
func LogEventFromMap(data map[string]any) (*LogEvent, error) {
	if errs := Validate("log_event", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	e := &LogEvent{Unmapped: collectUnmapped(data, logEventKnownKeys)}
	e.SchemaVersion = SchemaVersion
	if v, ok := mapString(data, "schema_version"); ok {
		e.SchemaVersion = v
	}
	e.Timestamp, _ = mapString(data, "timestamp")
	e.Channel, _ = mapString(data, "channel")
	e.Level, _ = mapString(data, "level")
	if v, ok := mapString(data, "message"); ok {
		e.Message = &v
	}
	if attrs, ok := mapMap(data, "attributes"); ok {
		e.Attributes = copyMap(attrs)
	}
	if v, ok := mapString(data, "correlation_id"); ok {
		e.CorrelationID = &v
	}
	if v, ok := mapString(data, "classification"); ok {
		e.Classification = &v
	}
	if v, present := data["@context"]; present {
		e.JSONLDContext = deepCopy(v)
	}
	if v, present := data["@type"]; present {
		e.JSONLDType = deepCopy(v)
	}
	if v, ok := mapString(data, "@id"); ok {
		e.JSONLDID = &v
	}
	return e, nil
}

// ParseLogEvent parses a JSON log event object.
func ParseLogEvent(data []byte) (*LogEvent, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return LogEventFromMap(obj)
}

// ToMap converts the log event to its JSON wire shape.
func (e LogEvent) ToMap() map[string]any {
	schemaVersion := e.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	out := map[string]any{
		"schema_version": schemaVersion,
		"timestamp":      e.Timestamp,
		"channel":        e.Channel,
		"level":          e.Level,
	}
	if e.Message != nil {
		out["message"] = *e.Message
	}
	if e.Attributes != nil {
		out["attributes"] = copyMap(e.Attributes)
	}
	if e.CorrelationID != nil {
		out["correlation_id"] = *e.CorrelationID
	}
	if e.Classification != nil {
		out["classification"] = *e.Classification
	}
	if e.JSONLDContext != nil {
		out["@context"] = deepCopy(e.JSONLDContext)
	}
	if e.JSONLDType != nil {
		out["@type"] = deepCopy(e.JSONLDType)
	}
	if e.JSONLDID != nil {
		out["@id"] = *e.JSONLDID
	}
	writeUnmapped(out, e.Unmapped, logEventKnownKeys)
	return out
}

// ---- Provenance -------------------------------------------------------------

var provenanceKnownKeys = keySet("tool", "schema_version", "input_digest", "correlation_id", "produced_at")

// InputDigest is the digest of the input a diagnostic set was produced from.
type InputDigest struct {
	Algorithm string
	Value     string
}

// Provenance records the producing tool, schema version and input digest of a
// Diagnostics payload.
type Provenance struct {
	Tool          map[string]any
	SchemaVersion string
	InputDigest   *InputDigest
	CorrelationID *string
	ProducedAt    *string
	Unmapped      map[string]any
}

// ProvenanceFromMap validates and builds a Provenance from a JSON-shaped map.
func ProvenanceFromMap(data map[string]any) (*Provenance, error) {
	if errs := Validate("provenance", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	p := &Provenance{Unmapped: collectUnmapped(data, provenanceKnownKeys)}
	if tool, ok := mapMap(data, "tool"); ok {
		p.Tool = copyMap(tool)
	}
	p.SchemaVersion, _ = mapString(data, "schema_version")
	if digest, ok := mapMap(data, "input_digest"); ok {
		d := &InputDigest{}
		d.Algorithm, _ = mapString(digest, "algorithm")
		d.Value, _ = mapString(digest, "value")
		p.InputDigest = d
	}
	if v, ok := mapString(data, "correlation_id"); ok {
		p.CorrelationID = &v
	}
	if v, ok := mapString(data, "produced_at"); ok {
		p.ProducedAt = &v
	}
	return p, nil
}

// ParseProvenance parses a JSON provenance object.
func ParseProvenance(data []byte) (*Provenance, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return ProvenanceFromMap(obj)
}

// ToMap converts the provenance to its JSON wire shape.
func (p Provenance) ToMap() map[string]any {
	out := map[string]any{}
	if p.Tool != nil {
		out["tool"] = copyMap(p.Tool)
	}
	if p.SchemaVersion != "" {
		out["schema_version"] = p.SchemaVersion
	}
	if p.InputDigest != nil {
		out["input_digest"] = map[string]any{
			"algorithm": p.InputDigest.Algorithm,
			"value":     p.InputDigest.Value,
		}
	}
	if p.CorrelationID != nil {
		out["correlation_id"] = *p.CorrelationID
	}
	if p.ProducedAt != nil {
		out["produced_at"] = *p.ProducedAt
	}
	writeUnmapped(out, p.Unmapped, provenanceKnownKeys)
	return out
}

// ---- Diagnostics ------------------------------------------------------------

var diagnosticsKnownKeys = keySet("schema_version", "diagnostics", "provenance", "@context", "@type", "@id", "unmapped")

// Diagnostics is a collection of Diagnostic messages exchanged as one payload.
type Diagnostics struct {
	SchemaVersion string
	Diagnostics   []*Diagnostic
	Provenance    *Provenance
	JSONLDContext any
	JSONLDType    any
	JSONLDID      *string
	Unmapped      map[string]any
}

// DiagnosticsFromMap validates and builds a Diagnostics payload from a
// JSON-shaped map, applying the same defaults and unmapped rules to each item.
func DiagnosticsFromMap(data map[string]any) (*Diagnostics, error) {
	if errs := Validate("diagnostics", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	collection := &Diagnostics{Unmapped: collectUnmapped(data, diagnosticsKnownKeys)}
	collection.SchemaVersion = SchemaVersion
	if v, ok := mapString(data, "schema_version"); ok {
		collection.SchemaVersion = v
	}
	items, _ := mapSlice(data, "diagnostics")
	collection.Diagnostics = make([]*Diagnostic, 0, len(items))
	for _, item := range items {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		d, err := DiagnosticFromMap(itemMap)
		if err != nil {
			return nil, err
		}
		collection.Diagnostics = append(collection.Diagnostics, d)
	}
	if provMap, ok := mapMap(data, "provenance"); ok {
		prov, err := ProvenanceFromMap(provMap)
		if err != nil {
			return nil, err
		}
		collection.Provenance = prov
	}
	if v, present := data["@context"]; present {
		collection.JSONLDContext = deepCopy(v)
	}
	if v, present := data["@type"]; present {
		collection.JSONLDType = deepCopy(v)
	}
	if v, ok := mapString(data, "@id"); ok {
		collection.JSONLDID = &v
	}
	return collection, nil
}

// ParseDiagnostics parses a JSON Diagnostics payload.
func ParseDiagnostics(data []byte) (*Diagnostics, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return DiagnosticsFromMap(obj)
}

// ToMap converts the Diagnostics payload to its JSON wire shape.
func (c Diagnostics) ToMap() map[string]any {
	schemaVersion := c.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	items := make([]any, len(c.Diagnostics))
	for i, d := range c.Diagnostics {
		items[i] = d.ToMap()
	}
	out := map[string]any{
		"schema_version": schemaVersion,
		"diagnostics":    items,
	}
	if c.Provenance != nil {
		out["provenance"] = c.Provenance.ToMap()
	}
	if c.JSONLDContext != nil {
		out["@context"] = deepCopy(c.JSONLDContext)
	}
	if c.JSONLDType != nil {
		out["@type"] = deepCopy(c.JSONLDType)
	}
	if c.JSONLDID != nil {
		out["@id"] = *c.JSONLDID
	}
	writeUnmapped(out, c.Unmapped, diagnosticsKnownKeys)
	return out
}

// ---- StreamEnvelope ---------------------------------------------------------

var streamEnvelopeKnownKeys = keySet(
	"schema_version", "seq", "timestamp", "correlation_id", "process", "message",
	"@context", "@type", "@id", "unmapped",
)

// StreamEnvelope is one record of a Precono JSONL stream wrapping a message.
type StreamEnvelope struct {
	Message       any // *Diagnostic, *Channel, *LogEvent or *Diagnostics
	SchemaVersion string
	Seq           *int
	Timestamp     *string
	CorrelationID *string
	Process       map[string]any
	JSONLDContext any
	JSONLDType    any
	JSONLDID      *string
	Unmapped      map[string]any
}

// ParseMessage parses a raw message map into its detected model type.
func ParseMessage(data map[string]any) (any, error) {
	switch DetectMessageTarget(data) {
	case "diagnostic":
		return DiagnosticFromMap(data)
	case "log_event":
		return LogEventFromMap(data)
	case "channel":
		return ChannelFromMap(data)
	case "diagnostics":
		return DiagnosticsFromMap(data)
	default:
		return nil, ValidationErrors{{Pointer: "/message", Keyword: "type"}}
	}
}

// StreamEnvelopeFromMap validates and builds a StreamEnvelope from a
// JSON-shaped map.
func StreamEnvelopeFromMap(data map[string]any) (*StreamEnvelope, error) {
	if errs := Validate("stream_envelope", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	env := &StreamEnvelope{Unmapped: collectUnmapped(data, streamEnvelopeKnownKeys)}
	env.SchemaVersion = SchemaVersion
	if v, ok := mapString(data, "schema_version"); ok {
		env.SchemaVersion = v
	}
	if messageMap, ok := mapMap(data, "message"); ok {
		message, err := ParseMessage(messageMap)
		if err != nil {
			return nil, err
		}
		env.Message = message
	}
	if v, ok := data["seq"]; ok {
		if n, ok := intValue(v); ok {
			env.Seq = &n
		}
	}
	if v, ok := mapString(data, "timestamp"); ok {
		env.Timestamp = &v
	}
	if v, ok := mapString(data, "correlation_id"); ok {
		env.CorrelationID = &v
	}
	if process, ok := mapMap(data, "process"); ok {
		env.Process = copyMap(process)
	}
	if v, present := data["@context"]; present {
		env.JSONLDContext = deepCopy(v)
	}
	if v, present := data["@type"]; present {
		env.JSONLDType = deepCopy(v)
	}
	if v, ok := mapString(data, "@id"); ok {
		env.JSONLDID = &v
	}
	return env, nil
}

// ParseStreamEnvelope parses a JSON stream envelope.
func ParseStreamEnvelope(data []byte) (*StreamEnvelope, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return StreamEnvelopeFromMap(obj)
}

func messageToMap(message any) any {
	if model, ok := message.(mapCarrier); ok {
		return model.ToMap()
	}
	if message == nil {
		return nil
	}
	return deepCopy(message)
}

// ToMap converts the envelope (and its parsed message) to its JSON wire shape.
func (e StreamEnvelope) ToMap() map[string]any {
	schemaVersion := e.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	out := map[string]any{
		"schema_version": schemaVersion,
	}
	if e.Seq != nil {
		out["seq"] = *e.Seq
	}
	if e.Timestamp != nil {
		out["timestamp"] = *e.Timestamp
	}
	if e.CorrelationID != nil {
		out["correlation_id"] = *e.CorrelationID
	}
	if e.Process != nil {
		out["process"] = copyMap(e.Process)
	}
	out["message"] = messageToMap(e.Message)
	if e.JSONLDContext != nil {
		out["@context"] = deepCopy(e.JSONLDContext)
	}
	if e.JSONLDType != nil {
		out["@type"] = deepCopy(e.JSONLDType)
	}
	if e.JSONLDID != nil {
		out["@id"] = *e.JSONLDID
	}
	writeUnmapped(out, e.Unmapped, streamEnvelopeKnownKeys)
	return out
}

// ---- shared list helpers ----------------------------------------------------

// diagnosticMapsFromAny normalizes a Diagnostics payload, a Diagnostic, a
// slice of diagnostics or a model into JSON-shaped diagnostic maps.
func diagnosticMapsFromAny(diagnostics any) ([]map[string]any, error) {
	switch v := diagnostics.(type) {
	case nil:
		return []map[string]any{}, nil
	case *Diagnostics:
		out := make([]map[string]any, len(v.Diagnostics))
		for i, d := range v.Diagnostics {
			out[i] = d.ToMap()
		}
		return out, nil
	case Diagnostics:
		out := make([]map[string]any, len(v.Diagnostics))
		for i, d := range v.Diagnostics {
			out[i] = d.ToMap()
		}
		return out, nil
	case *Diagnostic:
		if v == nil {
			return []map[string]any{}, nil
		}
		return []map[string]any{v.ToMap()}, nil
	case Diagnostic:
		return []map[string]any{v.ToMap()}, nil
	case map[string]any:
		if items, ok := v["diagnostics"]; ok {
			return diagnosticMapsFromAny(items)
		}
		if _, hasCode := v["code"]; hasCode {
			return []map[string]any{v}, nil
		}
		return []map[string]any{}, nil
	case []map[string]any:
		out := make([]map[string]any, len(v))
		copy(out, v)
		return out, nil
	case []*Diagnostic:
		out := make([]map[string]any, 0, len(v))
		for _, d := range v {
			if d != nil {
				out = append(out, d.ToMap())
			}
		}
		return out, nil
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, item := range v {
			if model, ok := item.(mapCarrier); ok {
				out = append(out, model.ToMap())
				continue
			}
			m, ok := item.(map[string]any)
			if !ok {
				return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
			}
			out = append(out, m)
		}
		return out, nil
	default:
		if model, ok := diagnostics.(mapCarrier); ok {
			return diagnosticMapsFromAny(model.ToMap())
		}
		// Last resort: normalize through JSON (handles []Diagnostic values).
		normalized := normalizeJSON(diagnostics)
		if arr, ok := normalized.([]any); ok {
			return diagnosticMapsFromAny(arr)
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
}

// asDiagnosticList normalizes a Diagnostics payload, a Diagnostic, or a
// sequence of diagnostics into validated Diagnostic models.
func asDiagnosticList(diagnostics any) ([]*Diagnostic, error) {
	switch v := diagnostics.(type) {
	case nil:
		return []*Diagnostic{}, nil
	case *Diagnostics:
		if v == nil {
			return []*Diagnostic{}, nil
		}
		return v.Diagnostics, nil
	case Diagnostics:
		return v.Diagnostics, nil
	case *Diagnostic:
		if v == nil {
			return []*Diagnostic{}, nil
		}
		return []*Diagnostic{v}, nil
	case Diagnostic:
		return []*Diagnostic{&v}, nil
	case map[string]any:
		if items, ok := v["diagnostics"]; ok {
			return asDiagnosticList(items)
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	case []*Diagnostic:
		return v, nil
	case []map[string]any:
		out := make([]*Diagnostic, 0, len(v))
		for _, item := range v {
			d, err := DiagnosticFromMap(item)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		return out, nil
	case []any:
		out := make([]*Diagnostic, 0, len(v))
		for _, item := range v {
			switch x := item.(type) {
			case *Diagnostic:
				out = append(out, x)
			case *Diagnostics:
				out = append(out, x.Diagnostics...)
			case map[string]any:
				d, err := DiagnosticFromMap(x)
				if err != nil {
					return nil, err
				}
				out = append(out, d)
			default:
				return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
			}
		}
		return out, nil
	default:
		normalized := normalizeJSON(diagnostics)
		if _, ok := normalized.([]any); ok {
			return asDiagnosticList(normalized)
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
}

// diagnosticMap extracts a single diagnostic map from a model or map.
func diagnosticMap(diagnostic any) (map[string]any, error) {
	switch v := diagnostic.(type) {
	case map[string]any:
		return v, nil
	case *Diagnostic:
		return v.ToMap(), nil
	case Diagnostic:
		return v.ToMap(), nil
	default:
		if model, ok := diagnostic.(mapCarrier); ok {
			return model.ToMap(), nil
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
}

// messageMap extracts a single message map from a model or map.
func messageMap(message any) (map[string]any, error) {
	switch v := message.(type) {
	case map[string]any:
		return v, nil
	default:
		if model, ok := message.(mapCarrier); ok {
			return model.ToMap(), nil
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
}
