# Implementation Plan: UniFi Network MCP Server

**Branch**: `001-unifi-network-mcp` (work is on `master`; no branch hook) | **Date**: 2026-12-04 |
**Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/001-unifi-network-mcp/spec.md`

## Summary

A read-only MCP server, written in Go, that gives AI agents structured access to the official UniFi
Network API (version 11.0.104 or later) on a UniFi Dream Machine Pro. One binary, `unifi-mcp`, has
two main commands:

- `setup`: an interactive terminal command. It stores the API key in the operator's Secret Service
  provider over D-Bus, pins the console's TLS public key, and writes a configuration file.
- `serve`: the MCP server on stdio. It offers 19 read-only tools for inventory, configuration, and
  device health.

Two independent controls enforce read-only behavior. Tool output contains only allow-listed fields.
Every controller connection must match a pinned SHA-256 SPKI fingerprint.

## Technical Context

**Language/Version**: Go (`go 1.26` directive; local toolchain 1.27.4)

**Primary Dependencies** (justified in [research.md](research.md)):

- `github.com/modelcontextprotocol/go-sdk` v1.9.0: MCP protocol (R2)
- `github.com/godbus/dbus/v5` v5.2.4: D-Bus transport for the Secret Service (R4)
- `github.com/spf13/pflag` v1.1.0: POSIX/GNU flags (R3)
- `golang.org/x/term` v0.48.0: no-echo prompt (R5)

All other functions use the standard library: `crypto/tls`, `net/http`, `encoding/json`,
`log/slog`, `net/netip`.

**Storage**: A JSON configuration file (`$XDG_CONFIG_HOME/unifi-mcp/config.json`, mode 0600) and
one Secret Service item. No database.

**Testing**: `go test -race` with coverage of 90% or more. A fake controller (`httptest` TLS
server with fixtures that contain canary secrets) and a fake Secret Service (interface fake).
Contract tests use the SDK's in-memory transports. Optional live tests use the `live` build tag
and the `UNIFI_MCP_LIVE=1` variable.

**Target Platform**: Linux (amd64, arm64) with a D-Bus session bus and a Secret Service provider.

**Project Type**: Single Go module. One CLI binary that contains the stdio MCP server and the setup
command.

**Performance Goals**: Each tool returns in less than 5 s for 50 devices and 500 clients (SC-002).

**Constraints**:

- No listening port.
- GET requests only.
- 10 s timeout for each request, 20 s deadline for each tool call, at most 2 retries.
- Standard output is reserved for the protocol.
- The API key is never on disk, in the environment, in arguments, or in logs.

**Scale/Scope**: One controller, one site, 19 tools, 3 commands.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle / Gate | Plan compliance | Status |
|---|---|---|
| I. Secrets not hard-coded, logged, or returned | Key only in Secret Service (FR-003). No key flag. Allow-listed output (R8). Log redaction tests (R14). Canary tests. | Pass |
| I. Input validated against an explicit schema | Tool input schemas with `additionalProperties: false` plus validators. Each response struct has `validate()` (R8). Configuration file validated (data model §1.1). | Pass |
| I. TLS verification on by default; opt-out explicit | Stricter than required: SPKI pin always required, and no opt-out (FR-004, R6). | Pass |
| I. State-changing operations separated | None exist. GET-only client plus transport guard (R7). | Pass |
| I. Least privilege | Read-only tools. Operator creates the key under a least-privilege account (spec Assumptions). | Pass |
| I. Dependencies pinned and scanned | `go.sum`, `govulncheck` in CI (R15). | Pass |
| II. Tests for each feature; ≥ 90% coverage; security paths and negative cases | Coverage gate in `make check` and CI. Negative tests for pins, permissions, secret store states, validation, and writes (quickstart §1). | Pass |
| II. Deterministic; no live controller needed | Fake controller and fake Secret Service. Live tests opt-in behind a build tag. | Pass |
| II. Contract tests for each MCP tool | [contracts/mcp-tools.md](contracts/mcp-tools.md) § Contract tests. | Pass |
| III. Idiomatic, linted, typed | `gofmt`, `golangci-lint` v2, `go vet`. Standard `cmd/` plus `internal/` layout. | Pass |
| IV. Minimal comments | Comments only for API quirks (for example `statusCode` type), the `InsecureSkipVerify` suppression, and security reasoning. | Pass |
| V. Simplicity; each dependency justified | 4 direct dependencies, each justified in research.md. No subcommand framework, no code generator, one set of types for decode and output. | Pass, with one item for review (below) |
| Security requirements: error text, log redaction, timeouts, bounded retries | R9, R10, R14. | Pass |

**MCP SDK dependency**: The SDK (R2) adds about seven transitive modules, including
`golang.org/x/oauth2`, which a stdio server does not use. The operator approved the SDK on
2026-12-04 because the protocol changes often.

**Post-design re-check (after Phase 1)**: No new violations. Two design results strengthen
compliance:

- Wi-Fi secrets (`passphrase`, `presharedKeys`) are pruned at decode time. No Go type declares
  them, so they cannot reach output or logs (R8).
- The `configuration` error category was added to FR-033 so that local-setup failures are
  reported without leaking details.

## Project Structure

### Documentation (this feature)

```text
specs/001-unifi-network-mcp/
├── spec.md
├── plan.md                 # This file
├── research.md             # Phase 0
├── data-model.md           # Phase 1
├── quickstart.md           # Phase 1
├── contracts/
│   ├── unifi-network-api-11.0.104.json   # Upstream API contract (input)
│   ├── mcp-tools.md        # Tool contract
│   └── cli.md              # Command-line contract
├── checklists/
│   └── requirements.md
└── tasks.md                # Phase 2 (/speckit-tasks)
```

### Source Code (repository root)

```text
cmd/
└── unifi-mcp/
    ├── main.go             # Global flags, command dispatch, exit codes
    ├── serve.go            # serve: load configuration and key, start the MCP stdio session
    ├── setup.go            # setup: interactive sequence (contracts/cli.md)
    ├── prompt.go           # Terminal prompts; no-echo key input
    └── *_test.go

internal/
├── config/                 # Configuration file: load, validate, permission check, atomic save
├── secret/                 # Secret Service client over D-Bus (OpenSession, SearchItems,
│                           #   GetSecrets, CreateItem, Locked)
├── transport/              # Controller connection: SPKI pinning, pin format, certificate
│                           #   capture, HTTP client, GET-only guard, timeouts, retries
├── unifi/                  # Network API client: endpoints, allow-listed response types,
│                           #   validate(), error classification, paging
│                           #   (probe_test.go: opt-in error probe, research R17)
├── tools/                  # MCP tool registration, argument validation, lookups,
│                           #   site summary, tool errors
└── testutil/
    └── fakeunifi/          # Fake controller (httptest TLS), request recorder,
        └── testdata/       #   JSON fixtures with canary secret values

.github/workflows/ci.yml    # Lint, test, coverage gate, govulncheck
.golangci.yml
Makefile                    # build, test, lint, cover, vuln, check
go.mod
go.sum
```

**Structure Decision**: Standard Go layout: thin `cmd/` for the CLI, and `internal/` packages for
logic, so that no package is importable from outside the module.

- The connection code is in `internal/transport`, not `net/`. A package named `net` hides the
  standard library `net` package in every file that imports both, and the connection code needs
  `net`.
- The `setup` sequence is in `cmd/unifi-mcp` as requested. Its prompts read from an `io.Reader`
  and write to an `io.Writer`, so `package main` tests can run it without a terminal.

## Deferred Scope

- FR-015 (client network derived from IP address and subnet, a MAY requirement): deferred by the
  operator on 2026-12-05. No task implements it.

## Complexity Tracking

No constitution violations to justify. The MCP SDK dependency is an approved exception to the
operator's general preference for local modules (research R2).
