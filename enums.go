package precono

// Shared Precono enum vocabularies, loaded from the embedded schema enums.
var (
	// Severities is the set of Diagnostic severities.
	Severities = enumValues("severity")
	// Levels is the set of LogEvent levels and Channel minimum levels.
	Levels = enumValues("level")
	// Statuses is the set of Diagnostic lifecycle statuses.
	Statuses = enumValues("status")
	// Classifications is the set of data classification labels, least to most
	// restrictive.
	Classifications = enumValues("classification")
	// Applicabilities is the set of fix applicability values.
	Applicabilities = enumValues("applicability")
)
