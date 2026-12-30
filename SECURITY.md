# Security Policy

## Supported versions

The latest released Precono Go runtime (0.1.x) and the current `main` branch
are supported with security fixes.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub private vulnerability
reporting:

https://github.com/precono/precono-go/security/advisories/new

Do not open a public issue for security problems. Reports are acknowledged as
soon as possible.

## Scope

The Precono Go runtime covers:

- JSON / JSONL parsing and model deserialization (`Diagnostic`, `Location`,
  `Channel`, `LogEvent`, `Diagnostics`, `Provenance`, `StreamEnvelope`,
  `Policy`),
- schema-driven validation and profile / registry validation,
- canonical JSON, content keys, policy evaluation, projections, stream,
  federation, fix application, agent context and migration helpers,
- the `precono` command-line interface.

## Threat model

Precono documents are untrusted input. Parsing and validation never execute
document content, never fetch remote references, and never read files other
than those named on the command line (or referenced by `--profile`,
`--registry` and `--output`). The runtime has no third-party dependencies.
