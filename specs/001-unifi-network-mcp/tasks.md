---

description: "Task list for the UniFi Network MCP Server"
---

# Tasks: UniFi Network MCP Server

**Input**: Design documents from `specs/001-unifi-network-mcp/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md),
[data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required. Constitution Principle II requires tests for every feature, contract tests
for every MCP tool, and coverage of 90% or more. SC-003, SC-004, SC-005, and SC-007 require
automated tests. Within each phase, write the test task first and confirm that it fails before
the implementing task.

**Organization**: Tasks are grouped by user story. Each story can be implemented and tested on its
own after Phase 2.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency on an incomplete task)
- **[Story]**: User story from spec.md (US1, US2, US3)
- Field citations use the form `data-model.md Entity.field`. data-model.md is the canonical
  source for field rules; tasks state a rule only when they narrow it.

## Path Conventions

Single Go module at the repository root (plan.md § Project Structure): `cmd/unifi-mcp/` for the
CLI, `internal/<package>/` for logic, tests next to the code (`*_test.go`), fixtures in
`testdata/` directories.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Module, layout, and quality-gate tooling

- [X] T001 Create `go.mod` with module path `github.com/bmoller/unifi-mcp` and `go 1.26`; add the four direct dependencies at the versions in plan.md § Technical Context; create package doc files `internal/config/doc.go`, `internal/secret/doc.go`, `internal/transport/doc.go`, `internal/unifi/doc.go`, `internal/tools/doc.go`, `internal/testutil/fakeunifi/doc.go`, each with a one-sentence package comment that states the package purpose (plan.md § Structure Decision)
- [X] T002 [P] Review license and maintenance status of every module in `go.sum` (direct and transitive) and record the result in `specs/001-unifi-network-mcp/research.md` as R18 (constitution § Security Requirements) (depends on T001)
- [X] T003 [P] Create `.golangci.yml` (golangci-lint v2) that enables `govet`, `staticcheck`, `errcheck`, `gosec`, `revive`, and the `gofmt` formatter, per research.md R15
- [X] T004 [P] Create `Makefile` with targets `build` (output `bin/unifi-mcp`), `test` (`go test -race ./...`), `cover` (coverage profile, fail when total is below 90%), `lint`, `vuln` (`govulncheck`, pinned version), `probe` (`go test -tags probe -run TestProbe ./internal/unifi/`), and `check` (lint, cover, vuln), per research.md R15 and R17
- [X] T005 [P] Create `.github/workflows/ci.yml` that runs `make check` on push and pull request with pinned tool versions, per research.md R15
- [X] T006 [P] Create `.gitignore` entries for `bin/`, `coverage.out`, and editor files

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Configuration, secret store, pinned transport, API client core, MCP server frame,
the CLI, and the setup command. All user stories depend on this phase.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

### Configuration file

- [X] T007 [P] Write tests in `internal/config/config_test.go`: valid load; rejection of each rule violation for `data-model.md Connection configuration.version`, `Connection configuration.host` (scheme, path, or user information present), `Connection configuration.siteId`, and `Connection configuration.pins` (zero pins, three pins, bad format, duplicates); refusal when the file mode grants any group or other permission; atomic save that creates the file `0600` and the directory `0700`; default path from `XDG_CONFIG_HOME`
- [X] T008 Implement `internal/config/config.go`: `Config` type with the fields of `data-model.md Connection configuration`, `Load(path)`, `Validate()`, `Save(path)` (temporary file in the same directory, then rename), and `DefaultPath()`, per research.md R12 (depends on T007)

### Secret store

- [X] T009 [P] Write tests in `internal/secret/secret_test.go` with a fake D-Bus object interface: store and read an item with the attributes and label in `data-model.md API key` (`API key.application`, `API key.host`, Label); `replace=true` on store; distinct errors for no provider, locked collection, and missing item; the `plain` session algorithm is requested; no `Unlock` call is ever made
- [X] T010 Implement `internal/secret/secret.go`: `Store` interface (`Get(ctx, host)`, `Set(ctx, host, key)`), a Secret Service implementation over `github.com/godbus/dbus/v5` using `OpenSession`, `SearchItems`, `GetSecrets`, `CreateItem`, and the `Locked` property on the `default` alias, and sentinel errors `ErrNoProvider`, `ErrLocked`, `ErrNotFound`, per research.md R4 (depends on T009)

### Pinned transport

- [X] T011 [P] Write tests in `internal/transport/pin_test.go`: parse and format of `data-model.md Connection configuration.pins` values; SPKI fingerprint of a generated certificate equals the value from the openssl pipeline in quickstart.md § 3 (precomputed in the test)
- [X] T012 [P] Write tests in `internal/transport/client_test.go` against `httptest` TLS servers: accept on pin match; refuse on mismatch, also for a certificate signed by a CA in the system pool substitute (SC-007); accept either of two pins; constructor refuses zero pins; `X-API-KEY` header present on every request; non-`GET` methods refused before network I/O (SC-004); per-request timeout; retries bounded to 2 for 502/503/504 and connection errors; 429 retried once only when `Retry-After` ≤ 2 s; mismatch error contains expected and presented fingerprints and no API key
- [X] T013 Implement `internal/transport/pin.go`: `Pin` type, `ParsePin`, `FormatPin`, `SPKIFingerprint(cert)` using the `sha256//<base64>` format, per research.md R6 (depends on T011)
- [X] T014 Implement `internal/transport/client.go`: `New(host string, pins []Pin, apiKey string)` that returns an `*http.Client` with TLS 1.2 minimum, `InsecureSkipVerify` with a `VerifyConnection` pin check (suppression comment states that the pin replaces chain verification), a GET-only `RoundTripper`, API key header injection, 10 s request timeout, and the retry policy in research.md R10 (depends on T012, T013)
- [X] T015 Implement `internal/transport/capture.go`: `CaptureCertificate(ctx, host)` that completes one TLS handshake, records the leaf certificate, and sends no HTTP request; add its tests to `internal/transport/capture_test.go`, per research.md R6 (depends on T013)

### Fake controller and fixtures

- [X] T016 Implement `internal/testutil/fakeunifi/server.go`: TLS `httptest` server under `/proxy/network/integration`, route table that serves fixture files, recorder of every method and path, API key check (401 with the error body shape from research.md R9), error injection per route, configurable latency, and a helper that returns the server's pin
- [X] T017 [P] Create `internal/testutil/fakeunifi/canary.go` with exported canary constants, and fixtures in `internal/testutil/fakeunifi/testdata/` for `/v1/info` and `/v1/sites` built from `contracts/unifi-network-api-11.0.104.json`; every fixture adds canary values in unknown fields and in secret fields where the contract has them, per research.md R8

### API client core

- [X] T018 [P] Write tests in `internal/unifi/validate_test.go`: UUID syntax; MAC parse and normalization to lower case with colons; IP parse (`net/netip`); RFC 3339 time; unknown enum value kept and warned once, per data-model.md § Common validation rules
- [X] T019 [P] Write tests in `internal/unifi/errors_test.go`: classification table in research.md R9 from fixtures in `internal/unifi/testdata/errors/` (start with hand-written fixtures from the contract example); `statusCode` accepted as number or string; `statusName` ignored; a list-endpoint 404 is `unsupported` when `/v1/info` reports a version older than 11.0.104 and `not_found` otherwise, with `/v1/info` read at most once; error text never contains the controller `message`, body, or API key; `data-model.md Tool error.category` values only
- [X] T020 [P] Write tests in `internal/unifi/client_test.go` against the fake controller: page decoding into `data-model.md Page.offset`, `Page.limit`, `Page.count`, `Page.totalCount`; unknown fields dropped; response body read limit of 1 MiB; failed `validate()` becomes `controller_error`; `filter` query built only from validated enum values; `ScanAll` stops at 1,000 items and sets `data-model.md Page.truncated`
- [X] T021 Implement `internal/unifi/validate.go`: helpers for the common validation rules in data-model.md (depends on T018)
- [X] T022 Implement `internal/unifi/errors.go`: `Error` type with `Category` (values of `data-model.md Tool error.category`) and server-written message, and `classify(resp, body, err)` per research.md R9, including the cached `/v1/info` version check that turns a list-endpoint 404 into `unsupported` on versions older than 11.0.104; debug log of `code` and `requestId` only (depends on T019)
- [X] T023 Implement `internal/unifi/client.go`: `Client` (transport, base path `/proxy/network/integration`, `siteID`), the single internal `get(ctx, path, query, out)` with 1 MiB body limit, `ListPage[T]`, and `ScanAll[T]` with the 1,000-item limit, per research.md R7, R8, R11 (depends on T014, T020, T021, T022)
- [X] T024 Implement `internal/unifi/sites.go`: `GetInfo` (`/v1/info`, `applicationVersion`) and `ListSites` (`id`, `internalReference`, `name`), with tests in `internal/unifi/sites_test.go` (depends on T017, T023)

### Error probe (research.md R17)

- [X] T025 Implement `internal/unifi/probe_test.go` behind build tag `probe`: load the normal configuration and secret store, run the seven GET-only cases in research.md R17, scrub `requestId`, `timestamp`, and `requestPath`, and write one fixture per case to `internal/unifi/testdata/errors/` (depends on T008, T010, T023)
- [X] T026 Operator checkpoint: the operator runs `make probe` against the console and reviews the fixture diff; then update the classification in `internal/unifi/errors.go`, the expectations in `internal/unifi/errors_test.go`, and the table in `specs/001-unifi-network-mcp/research.md` R9 to match the recorded responses (depends on T025; needs T035 for a configuration)

### MCP server frame

- [X] T027 [P] Write tests in `internal/tools/common_test.go`: argument validation for `offset` and `limit` (`data-model.md Page.offset`, `Page.limit`; contract default 50, range 1–200), UUID `*_id` arguments, and lookup filter exclusivity (contracts/mcp-tools.md § Argument rules); unknown argument rejected; validation errors send no controller request; `unifi.Error` maps to a tool result with `isError: true` and `structuredContent` of `data-model.md Tool error.category` and `Tool error.message`
- [X] T028 [P] Write tests in `internal/tools/security_test.go` that iterate a table of every registered tool with valid arguments against the fake controller and assert: `tools/list` annotations (`readOnlyHint: true`, `destructiveHint: false`, `idempotentHint: true`, `openWorldHint: false`); input schema has `additionalProperties: false`; output validates against the output schema; no canary value in output; only `GET` reached the fake controller; no output schema property name matches the secret-name pattern in research.md R8. The table starts empty and each story phase adds its tools
- [X] T029 Implement `internal/tools/common.go` (paging arguments, ID and lookup validation, error-to-result mapping, shared annotations) and `internal/tools/server.go` (`NewServer(client *unifi.Client, siteName string) *mcp.Server`, server name `unifi-mcp`, tools only), per contracts/mcp-tools.md (depends on T023, T027)

### CLI

- [X] T030 [P] Write tests in `cmd/unifi-mcp/main_test.go`: `-h` and `--help` print help and exit 0 for the program and each command; `-V`, `--version`, and `version` print the program version, Go version, and API version 11.0.104; unknown command or flag exits 2; `-c`/`--config` overrides the path, per contracts/cli.md
- [X] T031 Implement `cmd/unifi-mcp/main.go`: global flags with `github.com/spf13/pflag`, command dispatch for `serve`, `setup`, and `version`, and exit codes, per contracts/cli.md (depends on T030)
- [X] T032 [P] Write tests in `cmd/unifi-mcp/serve_test.go`: exit 1 with a message on standard error for each configuration failure in data-model.md § 1.1 and each secret store state in data-model.md § 1.2; standard output carries only protocol messages; `-l`/`--log-level` sets the level; a tool call over in-memory pipes succeeds against the fake controller
- [X] T033 Implement `cmd/unifi-mcp/serve.go`: start-up order in contracts/cli.md § serve, `log/slog` text handler on standard error, and the MCP stdio transport (depends on T008, T010, T014, T029, T031, T032)
- [X] T034 [P] Write tests in `cmd/unifi-mcp/setup_test.go` with scripted input and output, the fake controller, and a fake `secret.Store`: accept a presented fingerprint; refuse it (nothing saved, exit 1); pin mismatch offers replacement with default no; existing configuration values offered as defaults; `-y`/`--yes` keeps current values but never accepts a new fingerprint; one site selected automatically and a choice offered for several, with the `default` internal reference as the default choice (spec FR-005); `--site` by name or internal reference; warning when `applicationVersion` is older than 11.0.104; no terminal exits 2; nothing saved when the connection test fails; the API key never appears in output; saved configuration satisfies `data-model.md Connection configuration.pins` and `Connection configuration.siteId`
- [X] T035 Implement `cmd/unifi-mcp/prompt.go` (line prompts with defaults over `io.Reader`/`io.Writer`, no-echo key input with `golang.org/x/term`, yes/no prompt) and `cmd/unifi-mcp/setup.go` (the sequence in contracts/cli.md § setup, saving the key to the secret store and then the configuration file), per research.md R5, R6, R13 (depends on T008, T010, T015, T024, T031, T034)

**Checkpoint**: `unifi-mcp setup` configures a controller and `unifi-mcp serve` starts an MCP
session with no tools. `make check` passes.

---

## Phase 3: User Story 1 - Network inventory and status (Priority: P1) 🎯 MVP

**Goal**: Agents can list and look up devices and clients and get a site summary.

**Independent Test**: Against the fake controller, call `list_devices`, `get_device`,
`list_clients`, `get_client`, and `get_site_summary`, and compare output with the fixtures; live,
compare with the UniFi UI (quickstart.md § 3, steps 7–8).

### Tests for User Story 1

- [X] T036 [P] [US1] Create device, client, and WAN fixtures in `internal/testutil/fakeunifi/testdata/` (device overview and detail pages, all four client types, WAN page, client count responses for `limit=0`) with canary values, from `contracts/unifi-network-api-11.0.104.json`
- [X] T037 [P] [US1] Write tests in `internal/tools/devices_test.go`: `list_devices` paging, `state` filter sent as `state.eq('…')`, `mac`/`ip`/`name` lookups per spec FR-011a, `truncated` above the scan limit; `get_device` detail fields and `not_found`; contract checks from contracts/mcp-tools.md § Contract tests
- [X] T038 [P] [US1] Write tests in `internal/tools/clients_test.go`: `list_clients` paging, `type` filter, lookups per spec FR-011a (partial name ignoring case, MAC ignoring separators and case, exact IP), flat output per client type; `get_client`; contract checks
- [X] T039 [P] [US1] Write tests in `internal/tools/summary_test.go`: `get_site_summary` composes info, devices, WANs, and client counts; one failed sub-request returns a tool error; fan-out concurrency is at most 4

### Implementation for User Story 1

- [X] T040 [P] [US1] Implement `internal/unifi/devices.go`: overview and detail types with only the fields of `data-model.md Device.id`, `Device.name`, `Device.model`, `Device.macAddress`, `Device.ipAddress`, `Device.state`, `Device.supported`, `Device.firmwareVersion`, `Device.firmwareUpdatable`, `Device.features`, `Device.uplinkDeviceId`, `Device.adoptedAt`, `Device.ports`, `Device.radios`; `validate()`; `ListDevices`, `ScanDevices`, `GetDevice`; tests in `internal/unifi/devices_test.go`
- [X] T041 [P] [US1] Implement `internal/unifi/clients.go`: decode the `type`-discriminated union into one flat type with `data-model.md Client.id`, `Client.type`, `Client.name`, `Client.ipAddress`, `Client.connectedAt`, `Client.accessType`, `Client.macAddress`, `Client.uplinkDeviceId` (the last two only for WIRED and WIRELESS); `validate()`; `ListClients`, `ScanClients`, `GetClient`, `CountClientsByType`; tests in `internal/unifi/clients_test.go`
- [X] T042 [P] [US1] Implement `internal/unifi/wans.go`: `ListWANs` with `data-model.md WAN.id`, `WAN.name`; tests in `internal/unifi/wans_test.go`
- [X] T043 [US1] Implement `internal/tools/lookup.go`: name, MAC, and IP matchers per the lookup rules in data-model.md § 2.4, and scan-filter-page logic that sets `data-model.md Page.truncated`, per research.md R11 (depends on T023)
- [X] T044 [US1] Implement `internal/tools/devices.go`: `list_devices` and `get_device` with descriptions per contracts/mcp-tools.md § Tool descriptions (depends on T037, T040, T043)
- [X] T045 [US1] Implement `internal/tools/clients.go`: `list_clients` and `get_client` (depends on T038, T041, T043)
- [X] T046 [US1] Implement `internal/tools/summary.go`: `get_site_summary` with `data-model.md Site summary.siteId`, `Site summary.siteName`, `Site summary.devicesByState`, `Site summary.devicesWithFirmwareUpdate`, `Site summary.wans`, `Site summary.clientsByType`, `Site summary.applicationVersion`, concurrency limit 4 per research.md R10 (depends on T039, T040, T041, T042)
- [X] T047 [US1] Register the US1 tools in `internal/tools/server.go` and add them to the table in `internal/tools/security_test.go` (depends on T044, T045, T046)

**Checkpoint**: The four SC-001 questions about devices and clients work against the fake
controller. MVP complete.

---

## Phase 4: User Story 2 - Configuration inspection (Priority: P2)

**Goal**: Agents can read networks, Wi-Fi broadcasts, firewall zones and policies, ACL rules, DNS
policies, VPN servers and tunnels, and WANs, without secrets.

**Independent Test**: Against the fake controller, call each US2 tool and compare with fixtures;
confirm that the Wi-Fi canary passphrase never appears (SC-003). Live: compare with the UniFi UI.

### Tests for User Story 2

- [X] T048 [P] [US2] Create fixtures in `internal/testutil/fakeunifi/testdata/` for networks (overview page; gateway-managed detail with DHCP server and relay; switch-managed detail), Wi-Fi broadcasts (overview page; detail for each security type with canary `passphrase` and `presharedKeys`), firewall zones, policies, policy order, ACL rules and order, DNS policies of each type, VPN servers, and site-to-site tunnels, from `contracts/unifi-network-api-11.0.104.json`
- [X] T049 [P] [US2] Write tests in `internal/tools/networks_test.go`: `list_networks` overview fields; `get_network` detail fields, derived `subnet`, DHCP SERVER versus RELAY; contract checks
- [X] T050 [P] [US2] Write tests in `internal/tools/wifi_test.go`: `list_wifi_broadcasts`; `get_wifi_broadcast` detail fields for each security type; canary `passphrase` and `presharedKeys` absent from output and from debug logs; RADIUS profile reference present; contract checks
- [X] T051 [P] [US2] Write tests in `internal/tools/firewall_test.go`: `list_firewall_zones`, `list_firewall_policies` (with and without zone filters), `get_firewall_policy_order`; traffic filter variants; contract checks
- [X] T052 [P] [US2] Write tests in `internal/tools/acl_test.go`, `internal/tools/dns_test.go`, `internal/tools/vpn_test.go`, and `internal/tools/wans_test.go` for `list_acl_rules`, `get_acl_rule_order`, `list_dns_policies`, `list_vpn_servers`, `list_site_to_site_vpn_tunnels`, and `list_wans`; contract checks

### Implementation for User Story 2

- [X] T053 [P] [US2] Implement `internal/unifi/networks.go`: overview and detail types for `data-model.md Network.id`, `Network.name`, `Network.management`, `Network.enabled`, `Network.default`, `Network.vlanId`, `Network.origin`, `Network.zoneId`, `Network.isolationEnabled`, `Network.internetAccessEnabled`, `Network.gatewayIpAddress`, `Network.subnet` (derived CIDR), `Network.dhcp.mode`, `Network.dhcp.rangeStart`, `Network.dhcp.rangeStop`, `Network.dhcp.leaseTimeSeconds`, `Network.dhcp.dnsServers`, `Network.dhcp.domainName`; `validate()`; `ListNetworks`, `GetNetwork`; tests in `internal/unifi/networks_test.go`
- [X] T054 [P] [US2] Implement `internal/unifi/wifi.go`: overview type for `data-model.md Wi-Fi broadcast.id`, `Wi-Fi broadcast.name`, `Wi-Fi broadcast.type`, `Wi-Fi broadcast.enabled`, `Wi-Fi broadcast.securityType`, `Wi-Fi broadcast.networkType`, `Wi-Fi broadcast.networkId` (SPECIFIC only), `Wi-Fi broadcast.frequenciesGHz`, `Wi-Fi broadcast.hotspotType`, and a detail type with the detail-only fields `data-model.md Wi-Fi broadcast.hideName`, `Wi-Fi broadcast.clientIsolationEnabled`, `Wi-Fi broadcast.clientFilter.action`, `Wi-Fi broadcast.clientFilter.macAddresses`, `Wi-Fi broadcast.security.pmfMode`, `Wi-Fi broadcast.security.fastRoamingEnabled`, `Wi-Fi broadcast.security.wpa3FastRoamingEnabled`, `Wi-Fi broadcast.security.groupRekeyIntervalSeconds`, `Wi-Fi broadcast.security.securityMode`, `Wi-Fi broadcast.security.saeConfiguration`, `Wi-Fi broadcast.security.encryption`, `Wi-Fi broadcast.security.radiusProfileId`, `Wi-Fi broadcast.security.radiusNasIdType`, `Wi-Fi broadcast.security.radiusMacAddressFormat`, `Wi-Fi broadcast.bandSteeringEnabled`, `Wi-Fi broadcast.bssTransitionEnabled`, `Wi-Fi broadcast.mloEnabled`, `Wi-Fi broadcast.arpProxyEnabled`, `Wi-Fi broadcast.advertiseDeviceName`, `Wi-Fi broadcast.uapsdEnabled`, `Wi-Fi broadcast.multicastToUnicastConversionEnabled`, `Wi-Fi broadcast.multicastFilterAction`, `Wi-Fi broadcast.mdnsProxyMode`, `Wi-Fi broadcast.basicDataRateKbps`, `Wi-Fi broadcast.blackoutSchedule`; no type declares `passphrase` or `presharedKeys`; `ListWifiBroadcasts`, `GetWifiBroadcast`; tests in `internal/unifi/wifi_test.go` that decode a canary fixture and assert that the decoded value has no canary
- [X] T055 [P] [US2] Implement `internal/unifi/firewall.go`: types for `data-model.md Firewall zone.id`, `Firewall zone.name`, `Firewall zone.networkIds`, `Firewall zone.origin`; `Firewall policy.id`, `Firewall policy.name`, `Firewall policy.description`, `Firewall policy.enabled`, `Firewall policy.index`, `Firewall policy.actionType`, `Firewall policy.sourceZoneId`, `Firewall policy.destinationZoneId`, `Firewall policy.sourceTrafficFilter`, `Firewall policy.destinationTrafficFilter` (each variant declared from the contract), `Firewall policy.ipVersion`, `Firewall policy.connectionStates`, `Firewall policy.ipsecFilter`, `Firewall policy.loggingEnabled`, `Firewall policy.origin`; `Policy order.sourceZoneId`, `Policy order.destinationZoneId`, `Policy order.beforeSystemDefined`, `Policy order.afterSystemDefined`; `ListFirewallZones`, `ListFirewallPolicies` (zone filters built from validated UUIDs only), `GetFirewallPolicyOrder`; tests in `internal/unifi/firewall_test.go`
- [X] T056 [P] [US2] Implement `internal/unifi/acl.go` (`data-model.md ACL rule.id`, `ACL rule.type`, `ACL rule.name`, `ACL rule.description`, `ACL rule.enabled`, `ACL rule.action`, `ACL rule.index`, `ACL rule.sourceFilter`, `ACL rule.destinationFilter`, `ACL rule.enforcingDeviceIds`, `ACL rule.origin`, `ACL order.orderedAclRuleIds`), `internal/unifi/dns.go` (`data-model.md DNS policy.id`, `DNS policy.type`, `DNS policy.enabled`, `DNS policy.domain`, `DNS policy.origin`, and the type value fields listed in data-model.md § 2.10), and `internal/unifi/vpn.go` (`data-model.md VPN server.id`, `VPN server.type`, `VPN server.name`, `VPN server.enabled`, `VPN server.origin`, `Site-to-site VPN tunnel.id`, `Site-to-site VPN tunnel.type`, `Site-to-site VPN tunnel.name`, `Site-to-site VPN tunnel.origin`), with tests in matching `_test.go` files
- [X] T057 [US2] Implement `internal/tools/networks.go` and `internal/tools/wifi.go`: `list_networks`, `get_network` (description states that `subnet` is derived), `list_wifi_broadcasts`, `get_wifi_broadcast` (depends on T049, T050, T053, T054)
- [X] T058 [US2] Implement `internal/tools/firewall.go` and `internal/tools/acl.go`: `list_firewall_zones`, `list_firewall_policies`, `get_firewall_policy_order`, `list_acl_rules`, `get_acl_rule_order` (depends on T051, T052, T055, T056)
- [X] T059 [US2] Implement `internal/tools/dns.go`, `internal/tools/vpn.go`, and `internal/tools/wans.go`: `list_dns_policies`, `list_vpn_servers`, `list_site_to_site_vpn_tunnels`, `list_wans` (depends on T042, T052, T056)
- [X] T060 [US2] Register the US2 tools in `internal/tools/server.go` and add them to the table in `internal/tools/security_test.go` (depends on T057, T058, T059)

**Checkpoint**: All 18 tools of US1 and US2 pass the security table test. "Which VLAN does SSID Y
use?" works in two calls.

---

## Phase 5: User Story 3 - Device health (Priority: P3)

**Goal**: Agents can read the latest statistics for a device.

**Independent Test**: Against the fake controller, call `get_device_statistics` for a gateway, a
switch, and an access point; confirm that absent statistics are omitted.

### Tests for User Story 3

- [X] T061 [P] [US3] Create statistics fixtures in `internal/testutil/fakeunifi/testdata/` for a gateway, a switch, an access point with radios, and a device with missing statistics
- [X] T062 [P] [US3] Write tests in `internal/tools/statistics_test.go`: all fields returned when present; absent fields omitted and not zero; radio retry data for access points; `not_found` for an unknown device; contract checks

### Implementation for User Story 3

- [X] T063 [US3] Implement `internal/unifi/statistics.go`: type with pointer fields for `data-model.md Device statistics.uptimeSec`, `Device statistics.cpuUtilizationPct`, `Device statistics.memoryUtilizationPct`, `Device statistics.loadAverage1Min`, `Device statistics.loadAverage5Min`, `Device statistics.loadAverage15Min`, `Device statistics.lastHeartbeatAt`, `Device statistics.nextHeartbeatAt`, `Device statistics.uplinkTxRateBps`, `Device statistics.uplinkRxRateBps`, `Device statistics.radios`; `GetDeviceStatistics`; tests in `internal/unifi/statistics_test.go`
- [X] T064 [US3] Implement `internal/tools/statistics.go`: `get_device_statistics` with `data-model.md Device statistics.deviceId` from the argument (depends on T062, T063)
- [X] T065 [US3] Register `get_device_statistics` in `internal/tools/server.go` and add it to the table in `internal/tools/security_test.go` (depends on T064)

**Checkpoint**: All 19 tools pass the security table test.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: End-to-end verification of the success criteria, documentation, and release checks

- [X] T066 [P] Write `cmd/unifi-mcp/e2e_test.go`: run `serve` in-process over pipes with the fake controller and a fake secret store, call all 19 tools at log level `debug`, and assert that neither standard output, standard error, nor any tool result contains the API key or a canary value (SC-003, research.md R14)
- [X] T067 [P] Write `internal/tools/performance_test.go`: fake controller with 50 devices, 500 clients, and 50 ms latency for each request; every tool returns in less than 5 s (SC-002)
- [X] T068 [P] Write `internal/unifi/live_test.go` behind build tag `live` and `UNIFI_MCP_LIVE=1`: read-only calls to each endpoint with the normal configuration and secret store, per quickstart.md § 2
- [X] T069 [P] Write `README.md`: purpose, Linux and Secret Service requirements, build, `unifi-mcp setup`, pin cross-check with openssl, MCP client registration, tool list (link to contracts/mcp-tools.md), and the read-only and secret-handling guarantees
- [X] T070 Review all tool descriptions in `internal/tools/*.go` and package comments in `internal/*/doc.go` for constitution Principle IV (brief, no restated code, no history)
- [X] T071 Run a focused security review of the branch (`/security-review`) covering secret handling, TLS pinning, the setup command, and read-only enforcement; fix findings and record the result in `specs/001-unifi-network-mcp/checklists/security-review.md` (constitution § Security Requirements)
- [X] T072 Run `make check` (`Makefile`) and fix every lint, coverage (≥ 90%), and `govulncheck` finding across the repository
- [ ] T073 Operator validation: run quickstart.md § 3 against the console, including the SC-001 questions, the 20-item spot check (SC-006), the negative checks, and the setup time (SC-008); record results in `specs/001-unifi-network-mcp/checklists/validation.md`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies.
- **Foundational (Phase 2)**: Depends on Phase 1. Blocks all user stories.
  - T026 (probe checkpoint) needs the operator and a working `setup` (T035). User story work can
    start before T026 is done; T026 then adjusts only `internal/unifi/errors.go` and its tests.
- **User Stories (Phases 3–5)**: Depend on Phase 2. The stories do not depend on each other,
  with one exception: T059 (`list_wans`) reuses `internal/unifi/wans.go` from T042 (US1). If US2
  is built without US1, move T042 into US2.
- **Polish (Phase 6)**: T066 and T067 need all 19 tools. T069 and T070 can start after Phase 3.

### Within Each Phase

- Tests before implementation; confirm that the tests fail first.
- `internal/unifi` types before `internal/tools` tools.
- Registration and security-table task last in each story.

### Story Completion Order

```text
Phase 1 → Phase 2 ─┬─→ US1 (P1, MVP) ─┐
                   ├─→ US2 (P2) ──────┼─→ Phase 6
                   └─→ US3 (P3) ──────┘
```

---

## Parallel Examples

### Phase 2

```text
T007 internal/config/config_test.go
T009 internal/secret/secret_test.go
T011 internal/transport/pin_test.go
T012 internal/transport/client_test.go
T017 internal/testutil/fakeunifi/testdata/ + canary.go
T018 internal/unifi/validate_test.go
T019 internal/unifi/errors_test.go
T020 internal/unifi/client_test.go
T027 internal/tools/common_test.go
T030 cmd/unifi-mcp/main_test.go
```

### User Story 1

```text
T036 fixtures   T037 devices_test.go   T038 clients_test.go   T039 summary_test.go
then
T040 unifi/devices.go   T041 unifi/clients.go   T042 unifi/wans.go
```

### User Story 2

```text
T048 fixtures   T049–T052 tool tests
then
T053 networks.go   T054 wifi.go   T055 firewall.go   T056 acl.go, dns.go, vpn.go
```

### User Story 3

```text
T061 fixtures   T062 statistics_test.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 and Phase 2. The operator runs the probe (T026) as soon as `setup` works.
2. Complete Phase 3 (US1).
3. **Stop and validate**: register the server with an MCP client and ask the device and client
   questions in SC-001.

### Incremental Delivery

1. Setup + Foundational → configured, pinned, empty MCP server.
2. US1 → inventory and status (MVP).
3. US2 → configuration audit, including Wi-Fi detail without secrets.
4. US3 → device health.
5. Polish → end-to-end secret and performance tests, README, operator validation.

---

## Notes

- Each task names its files. `[P]` tasks touch different files and have no open dependency.
- Development sandbox: point `GOCACHE` and `GOMODCACHE` at a writable temporary directory, and do
  not run the probe or live tests in the sandbox (no route to private addresses).
- Commit after each task or logical group, only when the operator asks.
