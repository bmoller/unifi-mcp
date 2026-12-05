# Operator Validation: UniFi Network MCP Server

**Task**: T073 | **Date**: 2026-12-05 | **Scope**: quickstart.md § 3, SC-001, SC-006, SC-008, and
the negative checks

**Environment**: UniFi Network 11.0.104 at 192.168.1.1, site Default. Secret Service provider
ksecretd (KDE Plasma), default collection `kdewallet`. MCP client Claude Code (stdio, local
scope).

## Results

| Step | Check | Result | Evidence |
|---|---|---|---|
| 1 | Build | Pass | `make build` produces `bin/unifi-mcp`. |
| 2 | Flags | Pass | `-h`, `--help`, and `setup -h` exit 0. `--bogus` exits 2. |
| 3 | Independent pin computation | Not done | Optional. Step 9 shows the console pin `sha256//xuInZBmAubhabgkELdGjMRhlgL+rxK2yzQRi8hneMhA=`. |
| 4 | Setup | Pass | Done earlier on 2026-12-05. The configuration has mode `-rw-------` and contains no API key. |
| 5 | Stored key | Pass | `secret-tool search application unifi-mcp` lists 1 item, label `UniFi MCP API key (192.168.1.1)`, attributes `application=unifi-mcp`, `host=192.168.1.1`. |
| 6 | Register | Pass | `claude mcp add unifi -- …/bin/unifi-mcp serve`; `/mcp` shows `unifi` connected. |
| 7 | SC-001 | Pass | See SC-001. |
| 8 | SC-006 | Pass | See SC-006. |
| 9 | Negative checks | Pass | See negative checks. |
| 10 | MCP Inspector | Not done | Optional. The security table test checks `readOnlyHint: true` on all 19 tools. |

### SC-001: questions answered in at most two tool calls

Each question was asked in a clean context (`/clear` before each question).

| Question | Tool calls | Answer correct |
|---|---|---|
| What is connected right now? | 2 | Yes |
| Which access point is client X on? | 2 | Yes |
| Which devices need a firmware update? | 1 | Yes |
| Which VLAN does SSID Y use? (M0113R-guest, VLAN 666) | 2 | Yes |

### SC-006: spot check against the UniFi Network UI

More than 20 values were compared, with no mismatches:

- Devices (7): model, IP address, firmware version and update state, and state for each device;
  the connected-client count for each device.
- Clients (5): the details in the client tables for each device.
- Networks (2, Home and Guest): the network details.

### Negative checks

| Check | Expected | Result |
|---|---|---|
| Locked secret store | `serve` exits 1 with a message to unlock the store; the client shows the server as failed | Pass. `serve` exits 1 with `the secret store is locked; unlock it and try again`. A new Claude Code session shows `unifi` as failed. |
| Wrong pin | `connection` error with the expected and presented fingerprints | Pass. Tool result: `{"category":"connection","message":"connection refused: certificate public key sha256//xuInZBmAubhabgkELdGjMRhlgL+rxK2yzQRi8hneMhA= does not match the configured pin(s) sha256//AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}` |
| Configuration mode 0644 | `serve` exits 1 with a permission message | Pass. `serve` exits 1 with `configuration file must be accessible only by its owner (mode 0600): …/config.json has mode 0644`. |

### SC-008: setup time

Pass. Setup took about 30 seconds with the API key at hand (target: less than 5 minutes).

## Findings

| # | Finding | Resolution |
|---|---|---|
| 1 | The contract does not declare `broadcastingFrequenciesGHz` for IOT_OPTIMIZED Wi-Fi broadcasts, so `frequenciesGHz` was absent for them. An agent needed 5 tool calls to build a table of SSIDs with bands, and could only guess the band. The UniFi Network UI fixes that type to 2.4 GHz. | Fixed in 5a1e0a6. The server derives `[2.4]` when the controller sends no bands for an IOT_OPTIMIZED broadcast, and the tool descriptions mark the value as derived. A controller value takes precedence. Test: `TestWifiIoTFrequencies`. |
| 2 | When the configuration had the wrong mode or owner, the `serve` log message said "run 'unifi-mcp setup'", which does not repair permissions. | Fixed. The message tells the operator to set the owner and mode 0600. Only a missing or invalid file refers to setup. Test: `TestServeStartupFailures`. |
| 3 | On KDE Plasma, closing the wallet through the KWallet API (`qdbus6 … closeAllWallets`) did not lock the Secret Service collection that ksecretd serves, so the first locked-store attempt was not valid. | Procedure note added to quickstart.md § 3 step 9: lock the collection through the Secret Service API. No code change: `serve` correctly checks the `Locked` property of the default collection. |

## Not covered by live data

The console has 0 ACL rules, 0 DNS policies, and 0 VPN servers or tunnels. The tools for these, and
the ACL protocol and network ID, DHCP relay server, and RADIUS NAS ID fields, are covered only by
unit tests against contract-based fixtures.
