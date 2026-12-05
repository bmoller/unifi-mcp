# unifi-mcp

A read-only [Model Context Protocol](https://modelcontextprotocol.io) (MCP) server for the UniFi
Network application on a UniFi Dream Machine Pro. AI agents use it to read devices, clients,
networks, Wi-Fi, firewall, ACL, DNS, VPN, and WAN configuration, and device statistics. It cannot
change the network.

The server uses the official UniFi Network API (`/proxy/network/integration`), version 11.0.104 or
later, with an API key. It runs as a local process over standard input and output. It opens no
network port.

## Requirements

- Linux with a D-Bus session bus.
- A Secret Service provider (`org.freedesktop.secrets`), for example GNOME Keyring or KeePassXC
  with Secret Service integration on. To check: `busctl --user status org.freedesktop.secrets`.
- UniFi Network application 11.0.104 or later.
- An API key from the integration settings of the Network application. Create the key under an
  account with the least privilege that can read the site.
- Go 1.26 or later to build.

The API key is stored only in the Secret Service. There is no environment variable, command-line
flag, or file for the key.

## Build

```bash
make build        # writes bin/unifi-mcp
```

`unifi-mcp --version` shows the version that the go command records from Git: the tag for a build
of a tagged commit or for `go install github.com/bmoller/unifi-mcp/cmd/unifi-mcp@<tag>`, and a
pseudo-version for other builds. To set a different value, build with
`-ldflags "-X main.version=<value>"`.

## Set up

```bash
./bin/unifi-mcp setup --host 192.168.1.1
```

`setup` is interactive and needs a terminal. It does these steps:

1. Asks for the API key with echo off.
2. Connects with TLS, reads the console certificate, and shows its public-key fingerprint,
   subject, issuer, and validity dates. You accept or refuse the fingerprint.
3. Calls `/v1/info` and `/v1/sites` with the accepted pin and key, and shows the application
   version.
4. Asks for the site when the console has more than one.
5. Saves the API key in the Secret Service and writes the configuration file
   (`$XDG_CONFIG_HOME/unifi-mcp/config.json`, mode 0600). Nothing is saved before this step.

Flags: `-H/--host`, `-s/--site`, `-p/--pin` (repeat for a second pin, maximum 2), `-y/--yes`.
Run `unifi-mcp setup --help` for details. The full command-line contract is in
[specs/001-unifi-network-mcp/contracts/cli.md](specs/001-unifi-network-mcp/contracts/cli.md).

### Check the fingerprint independently

Compute the pin of the console with OpenSSL and compare it with the fingerprint that `setup`
shows (without the `sha256//` prefix):

```bash
openssl s_client -connect 192.168.1.1:443 </dev/null 2>/dev/null \
  | openssl x509 -pubkey -noout \
  | openssl pkey -pubin -outform der \
  | openssl dgst -sha256 -binary | base64
```

To give the pin in advance, use `--pin sha256//<base64>`. The format is the same as the
`--pinnedpubkey` option of curl.

When the console certificate changes, run `setup` again. A configured second pin lets you
prepare for a planned key change.

## Register with an MCP client

Claude Code:

```bash
claude mcp add unifi -- /absolute/path/to/bin/unifi-mcp serve
```

Other clients: run `/absolute/path/to/bin/unifi-mcp serve` as a stdio server. Use
`serve --log-level debug` to troubleshoot; logs go to standard error.

## Tools

| Tool | Returns |
|---|---|
| `get_site_summary` | Application version, device count by state, devices with a firmware update, WANs, client count by type |
| `list_devices`, `get_device` | Adopted devices; detail adds uplink, ports, and radios |
| `get_device_statistics` | Latest uptime, CPU, memory, load, uplink rates, radio retries |
| `list_clients`, `get_client` | Active clients of all types |
| `list_networks`, `get_network` | Networks and VLANs; detail adds subnet and DHCP |
| `list_wifi_broadcasts`, `get_wifi_broadcast` | SSIDs; detail adds security and radio settings, never passphrases |
| `list_firewall_zones`, `list_firewall_policies`, `get_firewall_policy_order` | Zone-based firewall |
| `list_acl_rules`, `get_acl_rule_order` | Switch ACL rules |
| `list_dns_policies` | Local DNS records and forwarded domains |
| `list_vpn_servers`, `list_site_to_site_vpn_tunnels` | VPN servers and tunnels, no keys |
| `list_wans` | WAN interfaces |

List tools take `offset` and `limit` (default 50, maximum 200). `list_devices` and `list_clients`
also take one lookup filter: `mac` (separators and letter case ignored), `ip` (exact), or `name`
(partial, letter case ignored). The full tool contract is in
[specs/001-unifi-network-mcp/contracts/mcp-tools.md](specs/001-unifi-network-mcp/contracts/mcp-tools.md).

## Security

- **Read-only.** Every tool has `readOnlyHint: true`. The HTTP client sends only `GET`; a
  transport guard refuses every other method.
- **TLS pinning.** Every connection must present a public key that matches a configured SHA-256
  SPKI pin. This also applies to certificates from a trusted CA. There is no option to turn it
  off. Redirects and proxies are not used.
- **API key.** Stored only in the Secret Service. Never written to the configuration file, the
  logs, or tool output.
- **Allow-listed output.** Tool output contains only defined fields. Unknown fields from the
  controller are dropped. Wi-Fi passphrases and preshared keys are not declared in any type, so
  they are dropped when the response is decoded.
- **Error text.** Tool errors contain a category and a short message written by this server, never
  controller response text.

## Development

```bash
make tools        # installs golangci-lint and govulncheck at pinned versions
make check        # lint, tests with -race and a 90% coverage gate, govulncheck
make live         # optional: read-only calls to the configured console
make probe        # optional: records controller error responses as test fixtures
```

`make live` and `make probe` read the normal configuration and Secret Service item, and send only
`GET` requests.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

Third-party modules have their own licenses (MIT, BSD-2-Clause, BSD-3-Clause, and Apache-2.0).
The review is in `specs/001-unifi-network-mcp/research.md` § R18.
