# Quickstart and Validation: UniFi Network MCP Server

**Feature**: [spec.md](spec.md) | **CLI**: [contracts/cli.md](contracts/cli.md) |
**Tools**: [contracts/mcp-tools.md](contracts/mcp-tools.md)

## Prerequisites

- Linux desktop session with a Secret Service provider (for example GNOME Keyring or KeePassXC with
  Secret Service integration on). Check: `busctl --user status org.freedesktop.secrets`.
- Go toolchain 1.26 or later.
- `golangci-lint` v2 and `govulncheck` (versions pinned in `Makefile`).
- For live validation only: a UniFi Dream Machine Pro with Network application 11.0.104 or later,
  and an API key created in the Network application's integration settings.

## 1. Automated checks (no controller needed)

```bash
make check      # format, lint, vet, tests with -race, coverage >= 90%, govulncheck
```

Expected: exit 0. The test suite uses a fake controller (`httptest` TLS server) and a fake Secret
Service, so it needs no network and no D-Bus session.

Scenarios that the suite must cover:

| Scenario | Spec reference |
|---|---|
| Every tool returns valid output against the fake controller | SC-005, Stories 1–3 |
| Only `GET` reaches the fake controller for all tools | SC-004, FR-021 |
| No canary secret value appears in tool output, errors, or debug logs | SC-003, FR-032 |
| Pin mismatch refused, also for a certificate signed by a trusted test CA; second pin accepted | SC-007, FR-004 |
| Configuration file with group/other permissions refused | FR-007 |
| Locked collection, missing item, and missing provider make `serve` exit 1 with a message | Edge cases |
| Unknown response fields dropped; output unchanged | FR-030a |
| Name lookup ignores case and matches partial names; MAC lookup ignores separators | FR-011a |

## 2. Opt-in live tests

```bash
UNIFI_MCP_LIVE=1 go test -tags live ./internal/unifi/...
```

The live tests read the normal configuration and secret store. They call only read endpoints.
They are excluded from `make check` (constitution Principle II).

Error probe (research R17), run once early in implementation and again after a Network
application upgrade:

```bash
make probe      # GET-only; writes fixtures to internal/unifi/testdata/errors/
```

Review the fixture diff before you commit it.

## 3. Manual end-to-end validation

1. Build: `make build` → `./bin/unifi-mcp`.
2. Flags: `./bin/unifi-mcp -h`, `./bin/unifi-mcp --help`, and `./bin/unifi-mcp setup -h` show
   help and exit 0. `./bin/unifi-mcp --bogus` exits 2.
3. Optional: compute the console pin independently, then compare it with the fingerprint that
   setup shows:

   ```bash
   openssl s_client -connect 192.168.1.1:443 </dev/null 2>/dev/null \
     | openssl x509 -pubkey -noout \
     | openssl pkey -pubin -outform der \
     | openssl dgst -sha256 -binary | base64
   ```

4. Setup: `./bin/unifi-mcp setup --host 192.168.1.1`. Type the API key (no echo). Compare the
   fingerprint, then accept it. Expected: the application version, the site, and the
   configuration path are shown. `ls -l ~/.config/unifi-mcp/config.json` shows `-rw-------`. The
   file contains no API key.
5. Check the stored key: `secret-tool search application unifi-mcp` lists one item for the host.
6. Register with an MCP client, for example Claude Code:

   ```bash
   claude mcp add unifi -- /absolute/path/to/bin/unifi-mcp serve
   ```

7. Ask the agent the SC-001 questions and count the tool calls (≤ 2 each):
   - "What is connected right now?"
   - "Which access point is client X on?"
   - "Which devices need a firmware update?"
   - "Which VLAN does SSID Y use?"
8. Spot check 20 items (devices, clients, networks) against the UniFi Network UI (SC-006).
9. Negative checks:
   - Lock the secret store and start a new agent session. Expected: `serve` exits 1 with a
     message that tells you to unlock the store (contracts/cli.md, `serve` step 2). The MCP client
     shows the server as failed. Lock the collection through the Secret Service API. On KDE
     Plasma, closing the wallet through the KWallet API does not lock the collection that
     ksecretd serves:

     ```bash
     coll=$(busctl --user call org.freedesktop.secrets /org/freedesktop/secrets \
       org.freedesktop.Secret.Service ReadAlias s default | cut -d'"' -f2)
     busctl --user call org.freedesktop.secrets /org/freedesktop/secrets \
       org.freedesktop.Secret.Service Lock ao 1 "$coll"
     busctl --user get-property org.freedesktop.secrets "$coll" \
       org.freedesktop.Secret.Collection Locked   # expect: b true
     ```

     To unlock, run `secret-tool search --unlock application unifi-mcp > /dev/null` and enter the
     password in the prompt.
   - Edit `pins` in the configuration to a wrong value. Expected: a `connection` error that shows
     the expected and presented fingerprints.
   - `chmod 644` the configuration file. Expected: `serve` exits 1 with a permission message.
10. Optional: inspect the protocol with the MCP Inspector:
    `npx @modelcontextprotocol/inspector ./bin/unifi-mcp serve`. Confirm that all 19 tools show
    `readOnlyHint: true`.
