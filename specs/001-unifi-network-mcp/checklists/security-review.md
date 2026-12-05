# Security Review: UniFi Network MCP Server

**Task**: T071 | **Date**: 2026-12-05 | **Scope**: secret handling, TLS pinning, the setup command,
read-only enforcement, output allow-list, error text, configuration file, resource limits

**Method**: Independent focused code review by a separate agent, followed by verification of each
finding against the code. The `/security-review` command was not used: it needs an `origin`
remote, and the repository has none.

## Findings

| # | Severity | Finding | Resolution |
|---|---|---|---|
| 1 | Medium | `setup` printed the certificate subject and issuer of the not-yet-trusted peer without sanitizing them. A man-in-the-middle can put terminal control sequences in the certificate to overwrite the fingerprint line that was printed before them. | Fixed. Controller-supplied text in `setup` (subject, issuer, site names, application version) passes through `printable()`, which replaces non-printable runes. The fingerprint is printed last, directly above the prompt. Tests: `TestPrintableStripsControlCharacters`, `TestSetupFingerprintPrintedLast`. |
| 2 | Low | Unknown enum values from the controller were logged in full, and the set of logged values could grow without limit. A non-string error `code` was logged as raw JSON (up to 64 KiB). | Fixed. Logged values are truncated to 64 bytes. The warner records at most 256 values. `code` is logged only when it is a JSON string. Tests: `TestEnumWarnerBounded`, `TestRawStringOnlyStrings`. |
| 3 | Low | `config.Load` checked the mode of the path before it opened the file (a time-of-check to time-of-use gap) and did not check the owner. `Save` kept the mode of an existing directory. | Fixed. `Load` checks the mode and owner on the open file handle. `Save` sets the directory to 0700. Test: `TestSaveTightensExistingDirectory`. |
| 4 | Low | If tool output does not match the inferred output schema, the SDK returns a JSON-RPC error instead of a structured tool error. | No change. Output contains only declared fields, so there is no leak. Inferred schemas allow `null` for slices. The security table test validates the output of every tool against its schema. |

## Requirements confirmed

- API key only in the Secret Service; not in environment, flags, files, logs, or tool output.
- SPKI pin checked on every handshake, also for CA-signed certificates; no opt-out, no redirects,
  no proxy. Certificate capture sends no HTTP request.
- Only `GET` reaches the controller. Path segments are validated UUIDs and are escaped. Filter
  expressions use only allow-listed enum values and validated UUIDs.
- No type declares a Wi-Fi passphrase or preshared key.
- Tool errors contain a category and a message written by the server.
- `setup` saves nothing before the connection test succeeds; fingerprint replacement defaults to
  no; `--yes` never accepts a new fingerprint; standard output stays empty.
- Response body limits (1 MiB, 64 KiB for errors), timeouts, and bounded retries.

## Accepted risk

- The Secret Service session uses the `plain` algorithm, so the key crosses the session bus
  without session encryption. The session bus is local to the user. This is the documented design
  (research R4).
