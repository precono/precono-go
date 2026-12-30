package precono

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	selectorSegmentRe = regexp.MustCompile(`^(\*|[A-Za-z_][A-Za-z0-9_]*)$`)
	sinkRe            = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://`)
	instantRe         = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?([Zz]|[+-]\d{2}:\d{2})$`)
)

var (
	levelOrder = map[string]int{
		"trace": 0, "debug": 1, "info": 2, "warn": 3, "error": 4, "fatal": 5,
	}
	severityOrder = map[string]int{
		"hint": 0, "info": 1, "warning": 2, "error": 3,
	}
	severityToLevel = map[string]string{
		"hint": "debug", "info": "info", "warning": "warn", "error": "error",
	}
)

// FilterRule is a parsed selector=level filter rule.
type FilterRule struct {
	Selector string
	Level    string
}

// RoutingRule is a parsed selector=>sink routing rule.
type RoutingRule struct {
	Selector string
	Sink     string
}

// Escalation promotes a diagnostic's severity in strict runs.
type Escalation struct {
	Selector string
	Severity string
}

// Suppression suppresses matching messages until Expires.
type Suppression struct {
	Selector string
	Owner    string
	Expires  string
	Reason   *string
}

// Sampling is the deterministic sampling configuration.
type Sampling struct {
	Rate float64
}

// Budget is the per-run emit budget.
type Budget struct {
	Max int
}

// Policy is a portable, model-aware policy document.
type Policy struct {
	SchemaVersion string
	Filter        *string
	Routing       *string
	Escalations   []Escalation
	Suppressions  []Suppression
	Sampling      *Sampling
	Budget        *Budget
}

// Decision is the outcome of evaluating a policy against one message.
type Decision struct {
	Emit     bool
	Sinks    []string
	Severity *string
	Reason   *string
}

// ToMap converts the decision to its JSON wire shape.
func (d Decision) ToMap() map[string]any {
	sinks := toAnySliceStrings(d.Sinks)
	if sinks == nil {
		sinks = []any{}
	}
	var severity any
	if d.Severity != nil {
		severity = *d.Severity
	}
	var reason any
	if d.Reason != nil {
		reason = *d.Reason
	}
	return map[string]any{
		"emit":     d.Emit,
		"sinks":    sinks,
		"severity": severity,
		"reason":   reason,
	}
}

func validateSelector(selector any, pointer string) (string, error) {
	s, ok := selector.(string)
	if !ok || s == "" {
		return "", ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
	}
	for _, segment := range strings.Split(s, ".") {
		if !selectorSegmentRe.MatchString(segment) {
			return "", ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
		}
	}
	return s, nil
}

func parseFilterRules(expr any, pointer string) ([]FilterRule, error) {
	s, ok := expr.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
	}
	rules := []FilterRule{}
	for _, raw := range strings.Split(s, ",") {
		part := strings.TrimSpace(raw)
		if part == "" {
			return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
		}
		selector, level, found := strings.Cut(part, "=")
		if !found {
			return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
		}
		selector = strings.TrimSpace(selector)
		level = strings.TrimSpace(level)
		validSelector, err := validateSelector(selector, pointer)
		if err != nil {
			return nil, err
		}
		if _, ok := levelOrder[level]; !ok {
			return nil, ValidationErrors{{Pointer: pointer, Keyword: "enum"}}
		}
		rules = append(rules, FilterRule{Selector: validSelector, Level: level})
	}
	return rules, nil
}

func parseRoutingRules(expr any, pointer string) ([]RoutingRule, error) {
	s, ok := expr.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
	}
	rules := []RoutingRule{}
	for _, raw := range strings.Split(s, ",") {
		part := strings.TrimSpace(raw)
		if part == "" {
			return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
		}
		selector, sink, found := strings.Cut(part, "=>")
		if !found {
			return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
		}
		selector = strings.TrimSpace(selector)
		sink = strings.TrimSpace(sink)
		validSelector, err := validateSelector(selector, pointer)
		if err != nil {
			return nil, err
		}
		if sink == "" || !sinkRe.MatchString(sink) {
			return nil, ValidationErrors{{Pointer: pointer, Keyword: "pattern"}}
		}
		rules = append(rules, RoutingRule{Selector: validSelector, Sink: sink})
	}
	return rules, nil
}

// ParseFilter parses a selector=level filter expression.
func ParseFilter(expr string) ([]FilterRule, error) {
	return parseFilterRules(expr, "/filter")
}

// ParseRouting parses a selector=>sink routing expression.
func ParseRouting(expr string) ([]RoutingRule, error) {
	return parseRoutingRules(expr, "/routing")
}

// PolicyFromMap validates a policy document and its filter/routing/selector
// grammar and returns the parsed Policy.
func PolicyFromMap(data map[string]any) (*Policy, error) {
	if errs := Validate("policy", data); len(errs) > 0 {
		return nil, ValidationErrors(errs)
	}
	policy := &Policy{SchemaVersion: SchemaVersion}
	if v, ok := mapString(data, "schema_version"); ok {
		policy.SchemaVersion = v
	}
	if v, ok := mapString(data, "filter"); ok {
		policy.Filter = &v
	}
	if v, ok := mapString(data, "routing"); ok {
		policy.Routing = &v
	}
	if raw, ok := mapSlice(data, "escalations"); ok {
		policy.Escalations = make([]Escalation, 0, len(raw))
		for _, item := range raw {
			m, _ := item.(map[string]any)
			var e Escalation
			e.Selector, _ = mapString(m, "selector")
			e.Severity, _ = mapString(m, "severity")
			policy.Escalations = append(policy.Escalations, e)
		}
	}
	if raw, ok := mapSlice(data, "suppressions"); ok {
		policy.Suppressions = make([]Suppression, 0, len(raw))
		for _, item := range raw {
			m, _ := item.(map[string]any)
			var s Suppression
			s.Selector, _ = mapString(m, "selector")
			s.Owner, _ = mapString(m, "owner")
			s.Expires, _ = mapString(m, "expires")
			if reason, ok := mapString(m, "reason"); ok {
				s.Reason = &reason
			}
			policy.Suppressions = append(policy.Suppressions, s)
		}
	}
	if sampling, ok := mapMap(data, "sampling"); ok {
		rate, _ := asFloat(sampling["rate"])
		policy.Sampling = &Sampling{Rate: rate}
	}
	if budget, ok := mapMap(data, "budget"); ok {
		max, _ := intValue(budget["max"])
		policy.Budget = &Budget{Max: max}
	}

	if policy.Filter != nil {
		if _, err := parseFilterRules(*policy.Filter, "/filter"); err != nil {
			return nil, err
		}
	}
	if policy.Routing != nil {
		if _, err := parseRoutingRules(*policy.Routing, "/routing"); err != nil {
			return nil, err
		}
	}
	for index, entry := range policy.Escalations {
		if _, err := validateSelector(entry.Selector, fmt.Sprintf("/escalations/%d/selector", index)); err != nil {
			return nil, err
		}
	}
	for index, entry := range policy.Suppressions {
		if _, err := validateSelector(entry.Selector, fmt.Sprintf("/suppressions/%d/selector", index)); err != nil {
			return nil, err
		}
	}
	return policy, nil
}

// ParsePolicy parses a JSON policy document.
func ParsePolicy(data []byte) (*Policy, error) {
	obj, err := decodeJSONObject(data)
	if err != nil {
		return nil, err
	}
	return PolicyFromMap(obj)
}

// ToMap converts the policy to its JSON wire shape.
func (p Policy) ToMap() map[string]any {
	schemaVersion := p.SchemaVersion
	if schemaVersion == "" {
		schemaVersion = SchemaVersion
	}
	out := map[string]any{"schema_version": schemaVersion}
	if p.Filter != nil {
		out["filter"] = *p.Filter
	}
	if p.Routing != nil {
		out["routing"] = *p.Routing
	}
	if p.Escalations != nil {
		items := make([]any, len(p.Escalations))
		for i, e := range p.Escalations {
			items[i] = map[string]any{"selector": e.Selector, "severity": e.Severity}
		}
		out["escalations"] = items
	}
	if p.Suppressions != nil {
		items := make([]any, len(p.Suppressions))
		for i, s := range p.Suppressions {
			entry := map[string]any{"selector": s.Selector, "owner": s.Owner, "expires": s.Expires}
			if s.Reason != nil {
				entry["reason"] = *s.Reason
			}
			items[i] = entry
		}
		out["suppressions"] = items
	}
	if p.Sampling != nil {
		out["sampling"] = map[string]any{"rate": p.Sampling.Rate}
	}
	if p.Budget != nil {
		out["budget"] = map[string]any{"max": p.Budget.Max}
	}
	return out
}

func parseInstant(value string) (time.Time, error) {
	match := instantRe.FindStringSubmatch(value)
	if match == nil {
		return time.Time{}, fmt.Errorf("precono: invalid RFC 3339 timestamp: %q", value)
	}
	parts := make([]int, 6)
	for i := 0; i < 6; i++ {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return time.Time{}, fmt.Errorf("precono: invalid RFC 3339 timestamp: %q", value)
		}
		parts[i] = n
	}
	fraction := match[7]
	for len(fraction) < 6 {
		fraction += "0"
	}
	micro, err := strconv.Atoi(fraction[:6])
	if err != nil {
		return time.Time{}, fmt.Errorf("precono: invalid RFC 3339 timestamp: %q", value)
	}
	zone := match[8]
	location := time.UTC
	if zone != "Z" && zone != "z" {
		sign := 1
		if zone[0] == '-' {
			sign = -1
		}
		hours, _ := strconv.Atoi(zone[1:3])
		minutes, _ := strconv.Atoi(zone[4:6])
		location = time.FixedZone("", sign*(hours*3600+minutes*60))
	}
	return time.Date(parts[0], time.Month(parts[1]), parts[2], parts[3], parts[4], parts[5], micro*1000, location), nil
}

func candidateNames(message map[string]any) []string {
	names := []string{}
	switch DetectMessageTarget(message) {
	case "diagnostic":
		if s, ok := mapString(message, "code"); ok {
			names = append(names, s)
		}
		if s, ok := mapString(message, "source"); ok {
			names = append(names, s)
		}
	case "log_event":
		if s, ok := mapString(message, "channel"); ok {
			names = append(names, s)
			names = append(names, strings.Split(s, ".")[0])
		}
	case "channel":
		if s, ok := mapString(message, "name"); ok {
			names = append(names, s)
		}
		if s, ok := mapString(message, "source"); ok {
			names = append(names, s)
		}
	}
	return names
}

func selectorMatches(selector string, names []string) bool {
	segments := strings.Split(selector, ".")
	for _, name := range names {
		nameSegments := strings.Split(name, ".")
		if len(segments) > len(nameSegments) {
			continue
		}
		matched := true
		for i, segment := range segments {
			if segment != "*" && segment != nameSegments[i] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// mostSpecific returns the index of the most specific matching selector: the
// most segments wins, ties go to the last rule.
func mostSpecific(selectors []string, names []string) (int, bool) {
	best := -1
	bestLength := -1
	for i, selector := range selectors {
		if !selectorMatches(selector, names) {
			continue
		}
		length := len(strings.Split(selector, "."))
		if length >= bestLength {
			best = i
			bestLength = length
		}
	}
	return best, best >= 0
}

func stringPointer(s string) *string {
	v := s
	return &v
}

func evaluatePolicy(policy *Policy, message any, now string) (Decision, error) {
	messageData, err := messageMap(message)
	if err != nil {
		return Decision{}, err
	}
	target := DetectMessageTarget(messageData)
	names := candidateNames(messageData)
	isDiagnostic := target == "diagnostic"

	var severity *string
	if isDiagnostic {
		if s, ok := mapString(messageData, "severity"); ok {
			severity = &s
		}
	}

	if isDiagnostic {
		selectors := make([]string, len(policy.Escalations))
		for i, entry := range policy.Escalations {
			selectors[i] = entry.Selector
		}
		if index, found := mostSpecific(selectors, names); found {
			candidate := policy.Escalations[index].Severity
			if candidateRank, ok := severityOrder[candidate]; ok && severity != nil {
				if currentRank, ok := severityOrder[*severity]; ok && candidateRank > currentRank {
					severity = stringPointer(candidate)
				}
			}
		}
	}

	sinks := []string{}
	if policy.Routing != nil {
		routing, err := parseRoutingRules(*policy.Routing, "/routing")
		if err != nil {
			return Decision{}, err
		}
		selectors := make([]string, len(routing))
		for i, rule := range routing {
			selectors[i] = rule.Selector
		}
		if index, found := mostSpecific(selectors, names); found {
			sinks = []string{routing[index].Sink}
		}
	}

	filterFailed := false
	if policy.Filter != nil {
		rules, err := parseFilterRules(*policy.Filter, "/filter")
		if err != nil {
			return Decision{}, err
		}
		selectors := make([]string, len(rules))
		for i, rule := range rules {
			selectors[i] = rule.Selector
		}
		if index, found := mostSpecific(selectors, names); found {
			effectiveLevel := ""
			if isDiagnostic && severity != nil {
				if level, ok := severityToLevel[*severity]; ok {
					effectiveLevel = level
				}
			} else if target == "log_event" {
				if level, ok := mapString(messageData, "level"); ok {
					effectiveLevel = level
				}
			}
			ruleThreshold, okRule := levelOrder[rules[index].Level]
			effectiveRank, okEffective := levelOrder[effectiveLevel]
			if okRule && okEffective && ruleThreshold > effectiveRank {
				filterFailed = true
			}
		}
	}

	suppressed := false
	nowInstant, err := parseInstant(now)
	if err != nil {
		return Decision{}, err
	}
	for _, entry := range policy.Suppressions {
		if !selectorMatches(entry.Selector, names) {
			continue
		}
		if entry.Expires == "" {
			continue
		}
		expires, err := parseInstant(entry.Expires)
		if err != nil {
			return Decision{}, err
		}
		if !expires.Before(nowInstant) {
			suppressed = true
			break
		}
	}

	sampledOut := false
	if policy.Sampling != nil {
		rate := policy.Sampling.Rate
		text, err := CanonicalJSON(messageData)
		if err != nil {
			return Decision{}, err
		}
		digest := sha256Hex(text)
		value, err := strconv.ParseUint(digest[:8], 16, 32)
		if err != nil {
			return Decision{}, err
		}
		if !(float64(value)/4294967296.0 < rate) {
			sampledOut = true
		}
	}

	var reason *string
	switch {
	case filterFailed:
		reason = stringPointer("filter")
	case suppressed:
		reason = stringPointer("suppression")
	case sampledOut:
		reason = stringPointer("sampling")
	}

	decision := Decision{
		Emit:     reason == nil,
		Sinks:    sinks,
		Severity: nil,
		Reason:   reason,
	}
	if isDiagnostic {
		decision.Severity = severity
	}
	return decision, nil
}

// EvaluatePolicy evaluates a policy against one message at instant now (an
// RFC 3339 timestamp).
func EvaluatePolicy(policy *Policy, message any, now string) (Decision, error) {
	if policy == nil {
		return Decision{}, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
	return evaluatePolicy(policy, message, now)
}

// ApplyPolicy evaluates a policy over messages in order, applying the emit
// budget: at most budget.max decisions may have emit=true; later
// otherwise-emitting messages get emit=false, reason="budget".
func ApplyPolicy(policy *Policy, messages []any, now string) ([]Decision, error) {
	if policy == nil {
		return nil, ValidationErrors{{Pointer: "", Keyword: "type"}}
	}
	var remaining *int
	if policy.Budget != nil {
		max := policy.Budget.Max
		remaining = &max
	}
	decisions := make([]Decision, 0, len(messages))
	for _, message := range messages {
		decision, err := evaluatePolicy(policy, message, now)
		if err != nil {
			return nil, err
		}
		if decision.Emit && remaining != nil {
			if *remaining <= 0 {
				decision.Emit = false
				decision.Reason = stringPointer("budget")
			} else {
				*remaining--
			}
		}
		decisions = append(decisions, decision)
	}
	return decisions, nil
}
