package precono

import (
	"regexp"
	"strings"
	"time"
)

var traceparentRe = regexp.MustCompile(`^00-([0-9a-fA-F]{32})-[0-9a-fA-F]{16}-[0-9a-fA-F]{2}$`)

func toMessageList(messages any) ([]any, error) {
	switch v := messages.(type) {
	case nil:
		return []any{}, nil
	case []any:
		return v, nil
	case []map[string]any:
		out := make([]any, len(v))
		for i, m := range v {
			out[i] = m
		}
		return out, nil
	case []*Diagnostic:
		out := make([]any, len(v))
		for i, d := range v {
			out[i] = d
		}
		return out, nil
	case *Diagnostics:
		if v == nil {
			return []any{}, nil
		}
		return toMessageList(v.Diagnostics)
	case Diagnostics:
		return toMessageList(v.Diagnostics)
	default:
		if _, ok := messages.(mapCarrier); ok {
			return []any{messages}, nil
		}
		if m, ok := messages.(map[string]any); ok {
			return []any{m}, nil
		}
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
}

func rawMessageMap(message any) any {
	if model, ok := message.(mapCarrier); ok {
		return model.ToMap()
	}
	return message
}

// StreamOption configures EncodeStream.
type StreamOption func(*streamOptions)

type streamOptions struct {
	Process       map[string]any
	CorrelationID *string
	Timestamp     *string
	StartSeq      int
}

// WithProcess sets the process metadata of every encoded envelope.
func WithProcess(process map[string]any) StreamOption {
	return func(o *streamOptions) {
		o.Process = process
	}
}

// WithCorrelationID sets the correlation id of every encoded envelope.
func WithCorrelationID(id string) StreamOption {
	return func(o *streamOptions) {
		o.CorrelationID = &id
	}
}

// WithTimestamp sets the timestamp of every encoded envelope.
func WithTimestamp(timestamp string) StreamOption {
	return func(o *streamOptions) {
		o.Timestamp = &timestamp
	}
}

// WithStartSeq sets the sequence number of the first encoded envelope.
func WithStartSeq(startSeq int) StreamOption {
	return func(o *streamOptions) {
		o.StartSeq = startSeq
	}
}

// EncodeStream encodes messages as LF-terminated canonical JSON stream
// envelopes. The timestamp defaults to the current UTC time.
func EncodeStream(messages any, options ...StreamOption) (string, error) {
	opts := streamOptions{}
	for _, option := range options {
		option(&opts)
	}
	list, err := toMessageList(messages)
	if err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	if opts.Timestamp != nil {
		stamp = *opts.Timestamp
	}
	var out strings.Builder
	for index, message := range list {
		envelope := map[string]any{
			"schema_version": SchemaVersion,
			"seq":            opts.StartSeq + index,
			"timestamp":      stamp,
			"message":        rawMessageMap(message),
		}
		if opts.CorrelationID != nil {
			envelope["correlation_id"] = *opts.CorrelationID
		}
		if opts.Process != nil {
			envelope["process"] = copyMap(opts.Process)
		}
		model, err := StreamEnvelopeFromMap(envelope)
		if err != nil {
			return "", err
		}
		text, err := CanonicalJSON(model.ToMap())
		if err != nil {
			return "", err
		}
		out.WriteString(text)
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// DecodeStream decodes JSONL text into parsed StreamEnvelope objects. Blank
// lines are ignored; invalid lines raise a validation error.
func DecodeStream(jsonl string) ([]*StreamEnvelope, error) {
	envelopes := []*StreamEnvelope{}
	for _, line := range strings.Split(jsonl, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		envelope, err := ParseStreamEnvelope([]byte(line))
		if err != nil {
			return nil, err
		}
		envelopes = append(envelopes, envelope)
	}
	return envelopes, nil
}

// SinkFromEnv resolves the configured sink from the environment:
// PRECONO_ENDPOINT, else PRECONO_SINK, else "jsonl://stdout".
func SinkFromEnv(env map[string]string) string {
	if endpoint := env["PRECONO_ENDPOINT"]; endpoint != "" {
		return endpoint
	}
	if sink := env["PRECONO_SINK"]; sink != "" {
		return sink
	}
	return "jsonl://stdout"
}

// CorrelationIDFromEnv resolves the correlation id from the environment:
// PRECONO_CORRELATION_ID, else the trace-id field of a W3C traceparent.
func CorrelationIDFromEnv(env map[string]string) (string, bool) {
	if explicit := env["PRECONO_CORRELATION_ID"]; explicit != "" {
		return explicit, true
	}
	if traceparent, ok := env["TRACEPARENT"]; ok {
		if match := traceparentRe.FindStringSubmatch(traceparent); match != nil {
			return match[1], true
		}
	}
	return "", false
}
