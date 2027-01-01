// Package precono implements the Precono diagnostics and logging-channel
// message contract (schema 0.3.0): a stdlib-only validator driven by the
// embedded Precono JSON Schema files, frozen value models with
// parse/serialize semantics, RFC 8785 canonical JSON, projections, policy
// evaluation, stream helpers, federation helpers, fix application, schema
// migration and CI-native outputs.
package precono

// Version is the version of this Go runtime.
const Version = "0.1.2"

// SchemaVersion is the Precono schema version implemented by this runtime.
const SchemaVersion = "0.3.0"
