# Research: UniFi Network MCP Server

**Feature**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md) | **Date**: 2026-12-04

Each item records a decision, the rationale, and the alternatives that were considered.

## R1. Language and toolchain

- **Decision**: Go. The `go` directive in `go.mod` is `1.26`. Development uses the local Go 1.27.4
  toolchain.
- **Rationale**: Operator requirement. Go 1.26 is the minimum that `golang.org/x/term` v0.48.0
  accepts, so a lower directive gives no benefit.
- **Alternatives considered**: None. The language is a fixed input.

## R2. MCP protocol implementation

- **Decision**: Use the official Go SDK, `github.com/modelcontextprotocol/go-sdk` v1.9.0, package
  `mcp`, with its stdio transport only.
- **Rationale**:
  - The protocol changes often. SDK v1.9.0 supports five protocol versions (2024-11-05 to
    2026-07-28). Version 2026-07-28 changes initialization (`server/discover`) and adds
    multi-round-trip requests. A local implementation must follow each change.
  - The SDK is maintained by the MCP project together with the Go team. It is more widely reviewed
    than a local implementation can be.
  - The SDK supplies tool input and output schemas, `structuredContent`, tool annotations
    (`readOnlyHint`), and in-memory transports for contract tests.
- **Cost**: The `mcp` package compiles in these third-party modules: `google/jsonschema-go`,
  `segmentio/encoding` (and `segmentio/asm`), `yosida95/uritemplate/v3`, `golang.org/x/oauth2`,
  `golang.org/x/sync`, `golang.org/x/time`. The OAuth code is compiled in but not used, because
  the server uses stdio only.
- **License**: The SDK is changing from MIT to Apache-2.0. Both are permissive.
- **Alternatives considered**:
  - *Local minimal JSON-RPC 2.0 server (`internal/mcp`)*: About 500 lines plus tests, standard
    library only, and hand-written output schemas that are easy to audit. Rejected because the
    project must then follow each protocol revision (2026-07-28 is a large change), and protocol
    defects become this project's defects.
- **Status**: Approved by the operator on 2026-12-04, as an exception to the general preference for
  small local modules over third-party imports.

## R3. Command-line flags

- **Decision**: `github.com/spf13/pflag` v1.1.0.
- **Rationale**: Gives POSIX/GNU flag syntax: `-h` and `--help`, `-p VALUE`, `--pin=VALUE`,
  combined short flags, and repeatable flags. The module has no dependencies. BSD-3-Clause.
- **Alternatives considered**:
  - *Standard library `flag`*: Accepts `-help` and `--help` as the same flag, cannot combine short
    flags, and needs manual aliases for each short name. It does not give Unix-style behavior.
  - *`spf13/cobra`*: Adds subcommand support, but has more dependencies. The CLI has three
    subcommands, and a `switch` statement is sufficient.

## R4. Secret Service client (D-Bus)

- **Decision**: `github.com/godbus/dbus/v5` v5.2.4 for D-Bus transport. A local package
  (`internal/secret`) implements the few Secret Service calls that the product needs.
- **Rationale**:
  - The D-Bus wire protocol and authentication handshake are complex parsing. A well-reviewed
    library is the correct choice (operator exception for complex parsing). godbus is the standard
    pure-Go D-Bus library. BSD-2-Clause. Its only dependency is `golang.org/x/sys`.
  - The Secret Service calls that the product needs are few: `OpenSession`, `SearchItems`,
    `GetSecrets`, `CreateItem`, and the `Locked` property. A local package of about 200 lines
    covers them.
- **Session algorithm**: `plain`. Rationale: the session bus is private to the operator's login
  session, and any process that can watch that bus can also ask the Secret Service for the item
  directly. The `dh-ietf1024-sha256-aes128-cbc-pkcs7` algorithm needs local Diffie-Hellman and
  AES-CBC code. That is local crypto code with no security gain on a single-user session bus.
- **Item identity**: Attributes `application=unifi-mcp` and `host=<controller host>`. Label
  `UniFi MCP API key (<host>)`. The item is stored in the `default` collection alias.
- **Locked collection**: The product does not call `Unlock`. It returns an error that tells the
  operator to unlock the secret store (spec edge case).
- **Alternatives considered**:
  - *`zalando/go-keyring`*: Also uses godbus with the `plain` algorithm, but adds Windows and macOS
    code that is out of scope, and gives less control over error categories.
  - *Calling the `secret-tool` program*: Adds a run-time program dependency and process-argument
    handling. Rejected.

## R5. Prompt without echo

- **Decision**: `golang.org/x/term` v0.48.0 (`term.ReadPassword`, `term.IsTerminal`).
- **Rationale**: Maintained by the Go project. Its only dependency is `golang.org/x/sys`, which
  godbus also uses.
- **Alternatives considered**: Direct `ioctl` calls through `golang.org/x/sys/unix`. This is the
  same dependency with more local code. Rejected.

## R6. TLS public-key pinning

- **Decision**: `crypto/tls` with `InsecureSkipVerify: true` and a `VerifyConnection` callback.
  The callback computes SHA-256 over the leaf certificate's `RawSubjectPublicKeyInfo` and accepts
  the connection only when the result matches one of the configured pins. `MinVersion` is TLS 1.2.
- **Rationale**:
  - The pin is the trust decision (FR-004). Chain and hostname checks cannot succeed for the
    console's default self-signed certificate, and the spec requires the pin also for
    CA-issued certificates.
  - `VerifyConnection` runs also when `InsecureSkipVerify` is set. The transport constructor
    requires at least one pin, so no code path can make a connection without a pin check.
  - Linters report `InsecureSkipVerify`. The suppression comment states that the pin check
    replaces chain verification.
- **Pin format**: `sha256//<base64 of SHA-256(SPKI DER)>`. This is the format that `curl
  --pinnedpubkey` uses, so the operator can test a pin with curl and compute it with `openssl`.
- **Fingerprint capture during setup**: The setup command makes one TLS handshake with a
  `VerifyConnection` callback that records the leaf certificate and fails the handshake. No HTTP
  request is sent before the operator accepts the fingerprint.
- **Alternatives considered**:
  - *Pin the whole certificate*: Rejected by clarification (renewals break the pin).
  - *Custom `RootCAs` with the self-signed certificate*: Fails for certificates without a matching
    SAN, and does not meet the pin requirement for CA-issued certificates.

## R7. Read-only enforcement

- **Decision**: Two independent controls.
  1. The UniFi client package exports only read functions. Its single internal request function
     always uses `GET`.
  2. The HTTP transport wraps `http.RoundTripper` and refuses any request whose method is not `GET`
     before network I/O. It returns an error that the test suite asserts.
- **Rationale**: FR-020, FR-021, SC-004. A defect in one control does not cause a write.
- **Tests**: The fake controller records every method and path. A test calls every tool with valid
  arguments and asserts that only `GET` requests reached the fake controller. A unit test asserts
  that the transport refuses `POST`, `PUT`, `PATCH`, and `DELETE`.

## R8. Output allow list and response validation

- **Decision**:
  - Response structs in `internal/unifi` declare only allow-listed fields. `encoding/json` drops
    every field that a struct does not declare. The secret fields in the contract are
    `passphrase` and `presharedKeys` in the Wi-Fi security configuration. No struct declares them,
    so they are pruned at decode time and never reach a Go value, a log, or the model.
  - `radiusConfiguration` is not secret. It contains only a RADIUS profile ID, a NAS ID type, and
    a MAC address format, and it is part of the allow list.
  - `get_wifi_broadcast` calls the detail endpoint. The raw response, which contains the
    passphrase, exists only in the HTTP response buffer during decode. The client reads the body
    with a size limit (1 MiB), decodes it, and drops the buffer. The client never logs response
    bodies (R14).
  - Each response struct has a `validate()` method. It checks required fields, UUID syntax, MAC
    and IP syntax, and enum values. A response that fails validation becomes a `controller_error`.
  - The tool output types are the same structs. This gives one allow list, not two.
- **Tests**:
  - Fixture responses contain canary values in secret and unknown fields (for example
    `"passphrase": "CANARY-7f3a"`). A test runs every tool and asserts that no output contains a
    canary value.
  - A schema test walks every tool output schema and fails when a property name matches
    `(?i)pass|secret|psk|presharedkey|password|token|apikey`.
- **Alternatives considered**:
  - *Generated client from the OpenAPI document (`oapi-codegen`)*: Generates every field,
    including secrets, and adds a code generator dependency. Rejected.
  - *`DisallowUnknownFields`*: Fails on every new controller field, which is the opposite of the
    spec edge case ("server drops them").

## R9. Controller error responses

- **Decision**: Decode the controller error body into a struct with `code`, `message`, and
  `requestId` as strings. Accept `statusCode` as a JSON number or a string, and ignore `statusName`.
  Classify the error by the HTTP status of the response first, and by `code` second:

  | HTTP status / condition | Error category |
  |---|---|
  | Dial, DNS, TLS handshake (not a pin mismatch), timeout | `connection` |
  | Pin mismatch | `connection` (message gives expected and presented fingerprints) |
  | 401, or `code` starts with `api.authentication.` | `authentication` |
  | 403 | `authorization` |
  | 400 or 422 | `validation` |
  | 404 | `not_found`, or `unsupported` when the API version is older than 11.0.104 (see below) |
  | 429, 5xx, body not valid JSON, failed response validation | `controller_error` |

  Confirmed by `make probe` on 2026-12-05 (R17): every recorded error response gets the expected
  category with no change to this table. The 401 body has a different shape and carries no `code`,
  so classification by HTTP status is necessary for it.

- **Version check for `unsupported`**: On a 404 from a list endpoint, the client reads
  `GET /v1/info` once, caches `applicationVersion` for the session, and returns `unsupported` when
  the version is older than 11.0.104. The server does not read the version at start-up, so `serve`
  starts also when the controller is not reachable.
- **Rationale**:
  - The example from the operator returns `statusCode: 400` with `statusName: "UNAUTHORIZED"`, so
    the controller fields can disagree with each other. The HTTP status and `code` are the most
    reliable signals.
  - The OpenAPI document declares `statusCode` as an integer, and the operator reports that the
    fields are strings. Tolerant decoding handles both.
- **Exposure**: Tool errors contain the category and a short message written by this server.
  They do not contain the controller `message` or the response body (FR-033). The log records
  `code` and `requestId` at debug level for correlation.

## R10. Retries, timeouts, concurrency

- **Decision**:
  - Timeout for each HTTP request: 10 s. Deadline for each tool call: 20 s.
  - Retries: up to 2 retries (3 attempts) for `GET` only, after connection-reset or timeout errors
    and HTTP 502, 503, and 504. Backoff 250 ms, then 500 ms.
  - HTTP 429: one retry when `Retry-After` is 2 s or less; otherwise `controller_error`.
  - Fan-out calls (site summary, client counts) run with a concurrency limit of 4.
- **Rationale**: FR-034 (bounded retries) and SC-002 (5 s target under normal conditions).

## R11. Paging and lookups

- **Decision**:
  - List tools take `offset` (default 0) and `limit` (default 50, maximum 200, the API maximum).
    The output includes `offset`, `limit`, `count`, and `totalCount`.
  - Lookup filters (`mac`, `ip`, `name`) on `list_clients` and `list_devices` run in the server.
    The client endpoint has no `name` filter, and the API does not document whether `like` ignores
    letter case. MAC addresses also need separator-insensitive matching (FR-011a). The
    server reads all pages up to a scan limit of 1,000 items (5 requests), filters, then applies
    `offset` and `limit` to the matches. If the scan limit is reached, the output sets
    `truncated: true`.
  - Client counts by type for the site summary use `limit=0` with `filter=type.eq('<TYPE>')` and
    read `totalCount`.
- **Rationale**: FR-011a and FR-031. 500 clients need 3 requests, which is within SC-002.

## R12. Configuration file

- **Decision**: JSON at `$XDG_CONFIG_HOME/unifi-mcp/config.json` (`os.UserConfigDir`). Mode `0600`,
  directory mode `0700`. The `--config` flag overrides the path. The setup command writes a
  temporary file in the same directory, then renames it (atomic replace). The server refuses to
  start when the file grants any permission to group or others.
- **Rationale**: JSON is in the standard library. XDG is the Linux convention. The permission
  check follows the OpenSSH model for private files.
- **Alternatives considered**: TOML or YAML. Both need a third-party parser. Rejected.

## R13. Site selection

- **Decision**: The setup command lists sites (`GET /v1/sites`). It selects the only site
  automatically, or asks the operator to select one when there are more. The site whose
  `internalReference` is `default` is the default choice (FR-005). `--site` accepts a site
  name or `internalReference` (for example `default`). The configuration stores the site `id`
  (UUID) and the name. The server uses the stored `id` and does not resolve the site again.

## R14. Logging

- **Decision**: `log/slog` text handler on standard error. Standard output carries only the MCP
  protocol. Default level `info`; `--log-level` sets `debug`, `info`, `warn`, or `error`.
- **Redaction**: No code path logs request headers, the API key, or response bodies. A test
  captures log output for a full tool run at `debug` level and asserts that the API key and canary
  values are absent (SC-003).

## R15. Quality gates

- **Decision**:
  - Format: `gofmt` (through `golangci-lint`).
  - Lint: `golangci-lint` v2 with `govet`, `staticcheck`, `errcheck`, `gosec`, `revive`, and
    `gofmt`. The CI job pins the version.
  - Type checking: the Go compiler (static types). `go vet` runs in the linter.
  - Tests: `go test -race -coverprofile`. A script fails the build when total coverage is below
    90%.
  - Vulnerabilities: `govulncheck`, with the version pinned in CI.
  - CI: GitHub Actions workflow `.github/workflows/ci.yml`. The repository has no remote yet. The
    workflow is ready for when one is added.
  - A `Makefile` gives the same targets for local use (`make check`).
- **Rationale**: Constitution Principle II, Principle III, and the quality gates.

## R16. Module path

- **Decision**: `github.com/bmoller/unifi-mcp`.
- **Rationale**: The operator's GitHub account. The repository has no remote yet. Change the path
  before the first commit of Go code if the repository will be hosted somewhere else.

## R17. Controller error probe

- **Decision**: An opt-in probe collects real error responses from the operator's controller
  early in implementation. The R9 classification table is then confirmed or corrected from the
  data.
- **Rationale**: The contract declares `statusCode` (32-bit integer) and `code` (descriptive
  string, for example `api.authentication.missing-credentials`), but lists no complete set of
  values. The one example pairs `statusCode` 400 with `statusName` `UNAUTHORIZED`.
- **Method**: A Go test behind the `probe` build tag (`make probe`). It uses the normal
  configuration, secret store, and pinned transport, and sends only `GET` requests:

  | Case | Request |
  |---|---|
  | No API key | `GET /v1/sites` without `X-API-KEY` |
  | Wrong API key | `GET /v1/sites` with a random key |
  | Malformed UUID | `GET /v1/sites/not-a-uuid/devices` |
  | Unknown UUID | `GET /v1/sites/{siteId}/devices/<random UUID>` |
  | Bad filter | `GET /v1/sites/{siteId}/devices?filter=name.bogus('x')` |
  | Limit above maximum | `GET /v1/sites/{siteId}/devices?limit=500` |
  | Unknown endpoint | `GET /v1/sites/{siteId}/does-not-exist` |

- **Output**: For each case: HTTP status, `statusCode`, `statusName`, `code`, and `message`. The
  probe replaces `requestId`, `timestamp`, `requestPath`, and the site ID with fixed values,
  replaces list items in a success body with an item count, and writes the results to
  `internal/unifi/testdata/errors/` as fixtures for the error classification tests.
- **Result (2026-12-05, Network application on the operator's console)**: All error cases match
  the categories the client expects. A missing or wrong API key gives HTTP 401 with the body
  `{"error":{"code":401,"message":"Unauthorized"}}`, not the documented error object.
  `limit=500` is not an error: the controller caps `limit` at 200 and returns HTTP 200. The
  tools reject a limit above 200 before they call the controller.
- **Execution**: The operator runs the probe on a host that can reach the console. The
  development sandbox cannot reach private addresses.

## R18. Dependency license and maintenance review

Reviewed 2026-12-05. Scope: every module whose packages are compiled into `unifi-mcp`. Modules
that are listed in `go.sum` only for module-graph resolution (tests and tools of dependencies)
are not compiled and are not part of the binary.

| Module | Version | License | Latest release | Assessment |
|---|---|---|---|---|
| `github.com/modelcontextprotocol/go-sdk` | v1.9.0 | MIT, moving to Apache-2.0 | 2026-11 | Active. Accepted (R2). |
| `github.com/google/jsonschema-go` | v0.4.3 | MIT | 2026-04 | Active; maintained with the SDK. |
| `github.com/segmentio/encoding` | v0.5.4 | MIT | 2026-03 | Active. |
| `github.com/segmentio/asm` | v1.1.3 | MIT | 2021-12 | No release since 2021. Small, stable assembly helpers used by `segmentio/encoding`. Accepted; watch `govulncheck`. |
| `github.com/yosida95/uritemplate/v3` | v3.0.2 | BSD-3-Clause | 2022-04 | No release since 2022. Small RFC 6570 parser; only resource templates use it, and this server registers none. Accepted. |
| `golang.org/x/oauth2` | v0.35.0 | BSD-3-Clause | 2026-01 | Go project. Compiled in, not used (stdio only). |
| `golang.org/x/sync` | v0.20.0 | BSD-3-Clause | 2026-02 | Go project. |
| `golang.org/x/time` | v0.15.0 | BSD-3-Clause | 2026-02 | Go project. |
| `golang.org/x/sys` | v0.50.0 | BSD-3-Clause | 2026-11 | Go project. |
| `golang.org/x/term` | v0.48.0 | BSD-3-Clause | 2026-11 | Go project (R5). |
| `github.com/godbus/dbus/v5` | v5.2.4 | BSD-2-Clause | 2026-10 | Active (R4). |
| `github.com/spf13/pflag` | v1.1.0 | BSD-3-Clause | 2026-10 | Active (R3). |

All licenses are permissive and compatible with each other. No module is archived.

Project license (decided 2026-12-05): Apache-2.0, in `LICENSE`. All licenses above are
compatible with it. A binary release must include the copyright and license text of each module
above; source distribution meets this through the module files.
