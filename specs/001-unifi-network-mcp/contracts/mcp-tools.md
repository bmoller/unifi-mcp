# Contract: MCP Tools

**Feature**: [../spec.md](../spec.md) | **Data model**: [../data-model.md](../data-model.md)

The server name in `initialize` is `unifi-mcp`. The server offers tools only (no resources, no
prompts). Every tool:

- has annotations `readOnlyHint: true`, `destructiveHint: false`, `idempotentHint: true`,
  `openWorldHint: false`;
- has an input schema with `additionalProperties: false`;
- returns `structuredContent` that matches its output schema, and the same JSON as one text
  content item for clients that do not read `structuredContent`;
- on failure, returns `isError: true` with `structuredContent` of type Tool error
  ([data-model §2.12](../data-model.md)).

Argument validation runs before any controller request. An argument error returns category
`validation`.

## Common arguments

| Argument | Type | Default | Rules |
|---|---|---|---|
| `offset` | integer | 0 | ≥ 0 |
| `limit` | integer | 50 | 1–200 |
| `*_id` | string | — | UUID |

## Tools

| # | Tool | Arguments | Output | Spec |
|---|---|---|---|---|
| 1 | `get_site_summary` | none | Site summary (§2.5) | FR-012 |
| 2 | `list_devices` | `offset`, `limit`, `state`?, `mac`?, `ip`?, `name`? | Page of Device (overview fields) | FR-010, FR-011a |
| 3 | `get_device` | `device_id` | Device (detail fields) | FR-010 |
| 4 | `get_device_statistics` | `device_id` | Device statistics (§2.3) | FR-014 |
| 5 | `list_clients` | `offset`, `limit`, `type`?, `mac`?, `ip`?, `name`? | Page of Client | FR-011, FR-011a |
| 6 | `get_client` | `client_id` | Client | FR-011 |
| 7 | `list_networks` | `offset`, `limit` | Page of Network (overview fields) | FR-013 |
| 8 | `get_network` | `network_id` | Network (detail fields) | FR-013 |
| 9 | `list_wifi_broadcasts` | `offset`, `limit` | Page of Wi-Fi broadcast | FR-013 |
| 10 | `get_wifi_broadcast` | `wifi_broadcast_id` | Wi-Fi broadcast (detail fields, no secrets) | FR-013 |
| 11 | `list_firewall_zones` | `offset`, `limit` | Page of Firewall zone | FR-013 |
| 12 | `list_firewall_policies` | `offset`, `limit`, `source_zone_id`?, `destination_zone_id`? | Page of Firewall policy | FR-013 |
| 13 | `get_firewall_policy_order` | `source_zone_id`, `destination_zone_id` | Policy order | FR-013 |
| 14 | `list_acl_rules` | `offset`, `limit` | Page of ACL rule | FR-013 |
| 15 | `get_acl_rule_order` | none | ACL order | FR-013 |
| 16 | `list_dns_policies` | `offset`, `limit` | Page of DNS policy | FR-013 |
| 17 | `list_vpn_servers` | `offset`, `limit` | Page of VPN server | FR-013 |
| 18 | `list_site_to_site_vpn_tunnels` | `offset`, `limit` | Page of Site-to-site VPN tunnel | FR-013 |
| 19 | `list_wans` | `offset`, `limit` | Page of WAN | FR-013 |

## Argument rules

- `mac`, `ip`, and `name` are lookup filters. At most one of them is allowed in a call. When one
  is present, the lookup runs in the server ([research R11](../research.md)).
  - `mac`: 12 hexadecimal digits, optionally separated by `:` or `-`.
  - `ip`: IPv4 or IPv6 address.
  - `name`: 1–128 characters.
- `state` (devices): one of the device state enum values in the API contract.
- `type` (clients): `WIRED`, `WIRELESS`, `VPN`, or `TELEPORT`.
- `list_devices` and `list_clients` without a lookup filter send `state` or `type` to the API as
  `filter=state.eq('…')` or `filter=type.eq('…')`. The server builds the filter only from
  validated enum values. Agent text is never placed in a filter expression.

## Tool descriptions

Each description states: what the tool returns, which fields are derived (for example `subnet`),
the paging behavior, and that the tool does not change the network. Descriptions are concise
(constitution Principle IV).

## Contract tests

For each tool, tests verify:

1. `tools/list` returns the tool with the annotations above and the documented input schema.
2. Invalid arguments (wrong type, unknown property, out-of-range `limit`, bad UUID, two lookup
   filters) return `validation` and send no controller request.
3. A valid call against the fake controller returns output that validates against the output
   schema.
4. The output contains no canary value from the fixtures.
5. Only `GET` requests reach the fake controller.
