# UniFi MCP Constitution

## Core Principles

### I. Security by Default

This server brokers access to network infrastructure, so every change MUST be secure by default.

- Secrets (controller credentials, API keys, tokens) MUST NOT be hard-coded, committed, logged,
  or returned in tool output. They MUST be loaded from the environment or a secrets store.
- All input crossing a trust boundary (MCP tool arguments, controller API responses, config
  files) MUST be validated against an explicit schema before use.
- TLS certificate verification MUST be enabled by default. Disabling it MUST require explicit,
  documented opt-in configuration.
- Operations that change network state MUST be clearly distinguished from read-only operations
  and MUST NOT run as a side effect of a read.
- Each component MUST hold only the privileges it needs; prefer read-only controller accounts
  where the feature allows.
- Dependencies MUST be pinned via a lockfile and scanned for known vulnerabilities.

Rationale: a compromised or misbehaving MCP server can expose credentials or disrupt a network.

### II. Comprehensive Test Coverage

Untested code is unfinished code.

- Every feature and bug fix MUST include automated tests. Bug fixes MUST include a regression
  test that fails before the fix.
- Line coverage MUST stay at or above 90% overall; new or changed code MUST NOT lower it.
- Security-relevant paths (authentication, input validation, secret handling, error paths) MUST
  have explicit tests, including negative cases.
- Tests MUST be deterministic and MUST NOT require a live UniFi controller; external calls are
  faked at the HTTP boundary. Optional live integration tests MUST be opt-in and isolated.
- Each MCP tool MUST have contract tests covering its input schema and output shape.

Rationale: tests are the primary guard against regressions and security mistakes.

### III. Idiomatic, Standards-Compliant Code

- Code MUST follow the official or dominant style guide for its language (e.g., PEP 8 for
  Python, the TypeScript/ESLint recommended rules for TypeScript, `gofmt`/Effective Go for Go).
- Formatting and linting MUST be automated and enforced in CI; code that fails them MUST NOT
  merge.
- Static type checking MUST be used where the language supports it, in strict mode.
- Follow established ecosystem conventions for project layout, error handling, packaging, and
  dependency management rather than inventing local ones.

Rationale: conventional code is easier to read, review, and secure.

### IV. Minimal, Purposeful Comments

- Comments MUST be brief and MUST explain only non-obvious intent: tricky logic, workarounds
  for controller API quirks, or security-sensitive reasoning.
- Comments MUST NOT restate what the code plainly does.
- Code MUST NOT contain development history (change logs, "previously did X", "fixed in…",
  author or date notes, commented-out code). Version control holds history.
- Public APIs and MCP tool descriptions MUST be documented concisely, since clients rely on them.

Rationale: clear code needs few comments; stale comments mislead.

### V. Simplicity Over Cleverness

- Choose the simplest design that meets current requirements (YAGNI). Do not add abstractions,
  configuration, or extension points without a present need.
- Prefer explicit, readable code over terse or clever constructs, even at the cost of a few
  extra lines.
- Prefer the standard library and well-established dependencies; each new dependency MUST be
  justified.
- Any added complexity MUST be justified in the plan or pull request and approved in review.

Rationale: simple code has fewer bugs and a smaller attack surface.

## Security Requirements

- Error messages returned to MCP clients MUST NOT leak secrets, stack traces, or internal
  controller details beyond what the client needs.
- Logs MUST redact credentials, session cookies, and tokens.
- Network calls MUST use timeouts; unbounded retries are prohibited.
- New dependencies MUST be reviewed for maintenance status and license before adoption.
- Security-sensitive changes (auth, secret handling, write operations) MUST receive a focused
  security review before merge.

## Development Workflow & Quality Gates

A change MAY merge only when all of the following pass:

1. Formatter, linter, and type checker report no errors.
2. The full test suite passes and the coverage threshold in Principle II is met.
3. Dependency vulnerability scan reports no unresolved high or critical issues.
4. Code review confirms compliance with this constitution, including justification of any
   complexity (Principle V) and absence of development-history comments (Principle IV).

## Governance

- This constitution supersedes other development practices for this project. Where guidance
  conflicts, this document wins.
- Amendments MUST be made by updating this file with a stated rationale and a version bump.
  Dependent Spec Kit artifacts read the constitution at runtime and MUST be checked for
  consistency after an amendment.
- Versioning follows semantic versioning: MAJOR for removing or redefining principles, MINOR for
  adding principles or materially expanding guidance, PATCH for clarifications and wording.
- Every plan (`/speckit-plan`) MUST include a constitution check, and every review MUST verify
  compliance. Deviations MUST be documented with justification.

**Version**: 1.0.0 | **Ratified**: 2026-12-04 | **Last Amended**: 2026-12-04
