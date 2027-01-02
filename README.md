# precono-go

Go runtime for **Precono** — the shared diagnostics and logging-channel message
contract (schema **0.3.0**).

The Go runtime claims the `core` conformance class.

The module has no third-party Go dependencies and requires Go 1.22 or later.
Validation, profile lint/registry checks and RFC 8785 canonical JSON run in the
Rust `precono-rs` core through the C ABI via cgo: prebuilt static libraries for
linux/amd64, linux/arm64, darwin/amd64, darwin/arm64 and windows/amd64 are
bundled in `native/lib/`, and the Rust sources are compiled from the published
`precono` crate. Building with `CGO_ENABLED=0` (or on another platform) falls
back to the pure-Go engine. It ships:

- a validator driven by the Precono JSON Schema files embedded in both the
  Rust core and the pure-Go fallback (JSON Schema 2020-12 subset used by
  Precono, plus the Precono extension keywords);
- value models for `Diagnostic`, `Location`, `Channel`, `LogEvent`,
  `Diagnostics`, `Provenance`, `StreamEnvelope` and `Policy` with the
  cross-runtime parse/serialize semantics (schema_version defaulting, unmapped
  unknown-field capture, JSON-LD keyword fields);
- RFC 8785 JSON Canonicalization Scheme (JCS) with ECMAScript number
  formatting;
- profile and profile-registry validation (namespace lint, extension
  declarations, strict code lifecycle checks);
- SARIF, LSP, LSP code-action and OTLP projections;
- SARIF 2.1.0 ingestion (`FromSarif`);
- derived computations (content keys, baselines, multiplicity escalation,
  profile digests, attestations, code resolution, profile descriptions);
- policy evaluation and application;
- stream helpers (`encode_stream`, `decode_stream`, environment discovery);
- federation helpers (schema negotiation, signed-profile trust status);
- the machine-applicable fix applier;
- agent context projection with token budgets;
- schema migration from 0.1/0.2 documents to 0.3.0;
- CI-native outputs: GitHub Actions annotations, JUnit XML, Checkstyle XML and
  Code Climate JSON;
- data classification helpers: rank resolution, effective classification,
  redaction for sinks and sink-policy restriction;
- the `precono` command-line interface.

## Installation

Library:

```sh
go get github.com/precono/precono-go
```

CLI:

```sh
go install github.com/precono/precono-go/cmd/precono@latest
```

Prebuilt `precono` CLI archives for linux/darwin/windows on amd64/arm64 are
attached to every GitHub release, together with `SHA256SUMS`, a deterministic
CycloneDX 1.5 `sbom.json` and build-provenance attestations.

The schema files are embedded in the package from the
[`precono-schema`](https://github.com/precono/precono-schema) submodule, so the
module is self-contained once downloaded. The cgo Rust core requires a C
compiler (gcc/clang/MSVC-compatible toolchain) at `go build` time; `native.go`
links the bundled static library for the host platform.

## Library usage

```go
package main

import (
	"fmt"

	"github.com/precono/precono-go"
)

func main() {
	// Validation: returns []precono.ValidationError with JSON Pointer and keyword.
	errs := precono.Validate("diagnostic", map[string]any{
		"code":     "ACME_PARSE_ERROR",
		"severity": "error",
		"message":  "Unexpected token",
		"source":   "acme",
	})
	fmt.Println(errs) // []

	// Parse: validates, applies schema_version = "0.3.0" and captures unknown
	// fields in Unmapped. Models serialize back with ToMap.
	diagnostic, err := precono.DiagnosticFromMap(map[string]any{
		"code":     "ACME_PARSE_ERROR",
		"severity": "error",
		"message":  "Unexpected token",
		"source":   "acme",
		"location": map[string]any{"artifact": "sources/a.adoc"},
		"future":   1, // preserved in Unmapped and written back on ToMap
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(diagnostic.ToMap())

	// RFC 8785 canonical JSON.
	canonical, _ := precono.CanonicalJSON(map[string]any{"b": 1, "a": 2})
	fmt.Println(canonical) // {"a":2,"b":1}

	// Content-addressed identity of a diagnostic.
	key, _ := precono.ContentKey(diagnostic)
	fmt.Println(key)

	// Profile-registry validation (strict mode checks the code dictionary).
	registry := precono.NewRegistry(profileFragment)
	errs = registry.Validate("diagnostic", diagnostic.ToMap(), true)
	fmt.Println(errs)
}
```

### API overview

Validation and schema data:

| Symbol | Purpose |
|---|---|
| `Validate(target, value)` | Validate a JSON-shaped value against `diagnostic`, `location`, `channel`, `log_event`, `diagnostics`, `provenance`, `stream_envelope` or `policy` |
| `ValidateProfile(profile)` | Profile metaschema plus namespace ownership lint |
| `ValidateWithRegistry(target, value, profiles, strict)` | Schema validation plus profile/registry rules (strict `unknown_code` / `deprecated_code`) |
| `DetectMessageTarget(value)`, `DetectDocumentTarget(value)` | Target dispatch rules |
| `SchemaTargetNames()`, `SchemaTargetText(name)` | Embedded schema documents (used by `precono schema`) |
| `Severities`, `Levels`, `Statuses`, `Classifications`, `Applicabilities` | Shared enum vocabularies |

Models (all expose `XFromMap`, `ParseX` for JSON bytes and `ToMap`):

`Diagnostic`, `Location`, `Range`, `Position`, `RelatedDiagnostic`, `Channel`,
`LogEvent`, `Diagnostics`, `Provenance`, `InputDigest`, `StreamEnvelope`,
`Policy`.

Canonical JSON and identity:

| Symbol | Purpose |
|---|---|
| `CanonicalJSON(value)` | RFC 8785 JCS text (UTF-16 key order, ECMAScript numbers, minimal string escaping) |
| `ContentKey(diagnostic, inputDigest ...string)` | SHA-256 content key |
| `ProfileDigest(profile)` | SHA-256 of the canonical profile without `signature` |
| `Registry`, `NewRegistry`, `Registry.ResolveCode`, `DescribeProfile` | Profile aggregation and discovery |

Projections: `ToSARIF`, `ToLSP`, `ToLSPCodeActions`, `ToOTLP`.

Ingestion: `FromSarif` (SARIF 2.1.0 log or array of logs to a `Diagnostics`
payload).

Derived: `FilterByArtifacts`, `EscalateMultiplicity`, `Baseline` (with `Diff`
and `Update`), `Attestation`.

Policy: `PolicyFromMap`, `ParsePolicy`, `ParseFilter`, `ParseRouting`,
`EvaluatePolicy`, `ApplyPolicy`.

Stream: `EncodeStream` (with `WithProcess`, `WithCorrelationID`,
`WithTimestamp`, `WithStartSeq`), `DecodeStream`, `SinkFromEnv`,
`CorrelationIDFromEnv`.

Federation: `NegotiateSchema`, `ProfileTrust`.

Fixes and agent context: `ApplyFixes` (`FixResult`), `ToAgentContext`.

Migration: `Migrate` (0.1/0.2 to 0.3.0, including legacy Location fields).

CI outputs: `ToGitHubAnnotations`, `ToJUnit`, `ToCheckstyle`,
`ToCodeClimate`.

Classification: `ClassificationRank`, `MostRestrictiveClassification`
(aliased as `ResolveClassification`), `EffectiveClassification`, `RedactValue`,
`RedactFields`, `RedactMessage`, `RestrictForSink`, `RestrictSinks`,
`SinkPolicy` and the `Redacted` placeholder.

## CLI

```sh
precono validate [--profile FILE]... [--registry FILE]... [--strict] FILE...
precono canonicalize FILE
precono collect --merge [--profile FILE]... [--registry FILE]... [--strict] [--output FILE] FILE...
precono schema [NAME]
precono version
precono migrate FILE
precono fix [--unsafe] [--in-place] DIAGNOSTICS_FILE ARTIFACT_FILE...
precono context [--budget N] FILE...
```

- `validate` reads JSON documents, JSON arrays of documents or JSONL, detects
  the document target (stream envelope, message target, provenance, policy) and
  reports `<file>: <pointer> [<keyword>]` violations.
- `canonicalize` prints the RFC 8785 canonical JSON of a document.
- `collect --merge` validates inputs (diagnostics, Diagnostics payloads and
  stream envelopes, JSON or JSONL) and emits one `Diagnostics` payload.
- `schema` lists schema targets or prints one embedded schema document.
- `migrate` prints the canonical JSON of a migrated 0.1/0.2 document.
- `fix` applies machine-applicable diagnostic edits to the given artifacts
  (offsets are Unicode scalar values; conflicting edits are skipped). With
  `--in-place` changed artifacts are rewritten; the result JSON
  (`sources`, `applied`, `skipped`) is printed as canonical JSON.
- `context` renders the diagnostics of the given files as deterministic agent
  context text, optionally truncated to a token budget.

Exit codes: `0` success, `1` validation or parse error, `2` usage or I/O error.

## Conformance

The [`precono-testsuite`](https://github.com/precono/precono-testsuite)
submodule is pinned to the schema 0.3.0 contract. `go test ./...` runs every
vector file in `testsuite/manifest.json` — **18 vector files, 440 cases**
(plus the 5 enum vocabularies in `enums.json`) — as individual subtests
through the public API. `testsuite` is pinned to
`299578328aba7c278e6bca7c8c69d5d3af23ed54`; `precono-schema` tracks its
`origin/main` (`045c1b9a734a92e7b941b0537faf55f8b8b16f4f`).

```sh
git submodule update --init --recursive
CGO_ENABLED=1 go test ./...   # runs every vector through the Rust core
go test -run TestNativeCore -v .   # asserts the Rust static library is linked
go vet ./...
gofmt -l .             # must print nothing
```

`native/lib/` is rebuilt with `scripts/build-native.sh` from the
`native/rust/` crate (which depends on the published `precono` 0.3.0 crate);
it requires the Rust targets plus `llvm-ar` and `llvm-objcopy`.
`native/lib/SHA256SUMS` records the bundled archives.

## Repository layout

| Path | Content |
|---|---|
| `precono.go`, `schema.go`, `validation.go`, `dispatch.go` | validation engine and pure-Go fallback |
| `native.go`, `native_json.go`, `native_stub.go`, `native/` | cgo binding, C header and bundled precono-rs static libraries |
| `models.go` | value models and parse/serialize |
| `canonical.go`, `enums.go`, `registry.go`, `derived.go` | canonical JSON, enums, registry, derived computations |
| `projections.go`, `policy.go`, `stream.go` | projections, policy evaluation, stream helpers |
| `sarif.go` | SARIF 2.1.0 ingestion |
| `federation.go`, `fixes.go`, `agent.go`, `migrate.go`, `ci_outputs.go`, `classification.go` | federation, fix applier, agent context, migration, CI outputs, classification |
| `cmd/precono/main.go` | the `precono` CLI |
| `conformance_test.go`, `edge_test.go` | conformance vectors and unit tests |
| `precono-schema/`, `testsuite/` | git submodules (schema 0.3.0, conformance vectors) |

## License

MIT — Copyright (c) 2026 Ribose Inc. See [LICENSE](LICENSE).
