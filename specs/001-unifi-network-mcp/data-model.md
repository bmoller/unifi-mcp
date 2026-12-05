# Data Model: UniFi Network MCP Server

**Feature**: [spec.md](spec.md) | **Plan**: [plan.md](plan.md) | **Date**: 2026-12-04

The product has no database. It has two local data stores (configuration file and secret store) and
read-only views of controller data.

Field names in tool output are the same as the controller API names (camelCase). The
"Source" column gives the API field. All fields not listed here are dropped (FR-030a). The API
contract is [contracts/unifi-network-api-11.0.104.json](contracts/unifi-network-api-11.0.104.json).

Common validation rules:

- **UUID**: 8-4-4-4-12 hexadecimal syntax. Used for all `id` fields and references.
- **MAC**: six octets. The server normalizes output to lower case with colons.
- **IP**: parses as an IPv4 or IPv6 address (`net/netip`).
- **Time**: RFC 3339.
- **Enum**: values outside the documented set are kept as given, and the server logs one warning
  for each new value. Rationale: a new controller release can add states. Rejecting the whole
  response for a new state is worse for the operator.

## 1. Local data

### 1.1 Connection configuration (file)

Path: `$XDG_CONFIG_HOME/unifi-mcp/config.json`, mode `0600`. Written only by the setup command.

| Field | Type | Rules |
|---|---|---|
| `version` | integer | Must be `1`. |
| `host` | string | Host name or IP address, with an optional `:port`. No scheme, path, or user information. |
| `siteId` | string | UUID. |
| `siteName` | string | Display only. |
| `pins` | array of string | 1 or 2 items. Each matches `^sha256//[A-Za-z0-9+/]{43}=$` (SHA-256 is 32 bytes). No duplicates. |

The file never contains the API key. The server refuses to start when:

- the file is missing, cannot be parsed, or breaks a rule above; or
- the file mode grants any permission to group or others.

### 1.2 API key (secret store)

| Attribute | Value |
|---|---|
| Collection | `default` alias (`/org/freedesktop/secrets/aliases/default`) |
| Label | `UniFi MCP API key (<host>)` |
| Attribute `application` | `unifi-mcp` |
| Attribute `host` | Same value as `host` in the configuration file |
| Secret content type | `text/plain` |

Relationship: one configuration file → one controller `host` → one secret item. The setup command
replaces the item for the same `host` (`CreateItem` with `replace=true`).

States that the server reports:

| State | Server behavior |
|---|---|
| No provider on the session bus | `serve` exits 1: start a Secret Service provider. |
| Collection locked | `serve` exits 1: unlock the secret store. |
| No item for `host` | `serve` exits 1: run `unifi-mcp setup`. |
| Item found | The server reads the key once at start and keeps it in memory. |

## 2. Controller data (tool output)

### 2.1 Page (all list tools)

| Field | Type | Notes |
|---|---|---|
| `offset` | integer | Requested offset. |
| `limit` | integer | Applied limit. |
| `count` | integer | Items in `data`. |
| `totalCount` | integer | All matching items. |
| `truncated` | boolean | Only when a server-side lookup reached the scan limit (1,000 items). |
| `data` | array | Items of the entity type. |

### 2.2 Device

Source: `GET /v1/sites/{siteId}/devices` (overview) and `/devices/{deviceId}` (detail).

| Field | Type | Source | Rules |
|---|---|---|---|
| `id` | string | `id` | UUID, required |
| `name` | string | `name` | required |
| `model` | string | `model` | required |
| `macAddress` | string | `macAddress` | MAC, required |
| `ipAddress` | string | `ipAddress` | IP, optional. The contract marks it as required, but a device that has not reported in can lack one. |
| `state` | string | `state` | enum (ONLINE, OFFLINE, PENDING_ADOPTION, UPDATING, …) |
| `supported` | boolean | `supported` | required |
| `firmwareVersion` | string | `firmwareVersion` | optional |
| `firmwareUpdatable` | boolean | `firmwareUpdatable` | required |
| `features` | array of string | `features` | overview only, for example `switching`, `accessPoint` |
| `uplinkDeviceId` | string | `uplink.deviceId` | detail only, UUID, optional |
| `adoptedAt` | string | `adoptedAt` | detail only, time, optional |
| `ports` | array | `interfaces.ports[]` | detail only: `idx`, `state`, `connector`, `maxSpeedMbps`, `speedMbps`, `poe.enabled`, `poe.state` |
| `radios` | array | `interfaces.radios[]` | detail only: `frequencyGHz`, `wlanStandard`, `channel`, `channelWidthMHz`, `txPowerMode` |

### 2.3 Device statistics

Source: `GET /v1/sites/{siteId}/devices/{deviceId}/statistics/latest`. A statistic that the
controller does not return is omitted from output, not set to zero (spec, Story 3, scenario 3).

| Field | Type | Source |
|---|---|---|
| `deviceId` | string | request argument |
| `uptimeSec` | integer | `uptimeSec` |
| `cpuUtilizationPct` | number | `cpuUtilizationPct` |
| `memoryUtilizationPct` | number | `memoryUtilizationPct` |
| `loadAverage1Min`, `loadAverage5Min`, `loadAverage15Min` | number | same names |
| `lastHeartbeatAt`, `nextHeartbeatAt` | string | same names |
| `uplinkTxRateBps`, `uplinkRxRateBps` | integer | `uplink.txRateBps`, `uplink.rxRateBps` |
| `radios` | array | `interfaces.radios[]`: `frequencyGHz`, `txRetriesPct` |

All fields are optional. Go types use pointers so that "absent" and "zero" stay different.

### 2.4 Client

Source: `GET /v1/sites/{siteId}/clients` and `/clients/{clientId}`. The API returns a
discriminated union on `type`. The server returns one flat object; fields that do not apply to a
type are omitted.

| Field | Type | Source | Applies to |
|---|---|---|---|
| `id` | string | `id` | all (UUID, required) |
| `type` | string | `type` | all: WIRED, WIRELESS, VPN, TELEPORT |
| `name` | string | `name` | all (required) |
| `ipAddress` | string | `ipAddress` | all (optional, IP) |
| `connectedAt` | string | `connectedAt` | all (optional, time) |
| `accessType` | string | `access.type` | all (GUEST or DEFAULT) |
| `macAddress` | string | `macAddress` | WIRED, WIRELESS (MAC) |
| `uplinkDeviceId` | string | `uplinkDeviceId` | WIRED, WIRELESS (UUID) |

Lookup rules (FR-011a): `name` matches when the client name contains the search text, ignoring
letter case. `mac` matches when both values are equal after removing `:` and `-` and changing to
lower case. `ip` matches by `netip.Addr` equality.

### 2.5 Site summary

Composed from `GET /v1/info`, `/devices` (all pages), `/wans`, and four `/clients` count requests.

| Field | Type | Notes |
|---|---|---|
| `siteId`, `siteName` | string | From the configuration. |
| `applicationVersion` | string | `/v1/info` `applicationVersion`. |
| `devicesByState` | object | Map from device state to count. |
| `devicesWithFirmwareUpdate` | array | Device `id`, `name`, `model`, `firmwareVersion`. |
| `wans` | array | WAN `id`, `name`. |
| `clientsByType` | object | Map from client type to count (`totalCount`). |

### 2.6 Network

List source: `/networks` (overview). Detail source: `/networks/{networkId}`.

| Field | Type | Source | Notes |
|---|---|---|---|
| `id`, `name` | string | same | required |
| `management` | string | `management` | GATEWAY, SWITCH, UNMANAGED |
| `enabled`, `default` | boolean | same | required |
| `vlanId` | integer | `vlanId` | 1–4094 (802.1Q range; the contract maximum of 4009 is treated as a documentation error) |
| `origin` | string | `metadata.origin` | |
| `zoneId` | string | `zoneId` | detail, gateway-managed only |
| `isolationEnabled`, `internetAccessEnabled` | boolean | same | detail, gateway-managed only |
| `subnet` | string | derived: `ipv4Configuration.hostIpAddress` + `prefixLength` → CIDR | detail; marked as derived in the tool description |
| `gatewayIpAddress` | string | `ipv4Configuration.hostIpAddress` | detail |
| `dhcp.mode` | string | `ipv4Configuration.dhcpConfiguration.mode` | SERVER or RELAY |
| `dhcp.rangeStart`, `dhcp.rangeStop` | string | `…dhcpConfiguration.ipAddressRange` | SERVER only |
| `dhcp.leaseTimeSeconds` | integer | same | SERVER only |
| `dhcp.dnsServers` | array of string | `…dnsServerIpAddressesOverride` | SERVER only |
| `dhcp.domainName` | string | same | SERVER only |
| `dhcp.relayServers` | array of string | `…dhcpServerIpAddresses` | RELAY only; IP |

### 2.7 Wi-Fi broadcast (SSID)

List source: `/wifi/broadcasts` (overview). Detail source: `/wifi/broadcasts/{id}`. The detail
response contains `passphrase` and `presharedKeys`. No type declares these fields, so they are
dropped at decode time (research R8).

| Field | Type | Source |
|---|---|---|
| `id`, `name` | string | same |
| `type` | string | STANDARD or IOT_OPTIMIZED |
| `enabled` | boolean | same |
| `securityType` | string | `securityConfiguration.type` (OPEN, WPA2_PERSONAL, …) |
| `networkType` | string | `network.type` (NATIVE or SPECIFIC) |
| `networkId` | string | `network.networkId` (SPECIFIC only) |
| `frequenciesGHz` | array of number | `broadcastingFrequenciesGHz`. The contract does not declare this field for IOT_OPTIMIZED; when it is absent for that type, derived as `[2.4]` (the UniFi Network UI fixes that type to 2.4 GHz) and marked as derived in the tool descriptions |
| `hotspotType` | string | `hotspotConfiguration.type` (optional) |

Detail-only fields (`get_wifi_broadcast`):

| Field | Type | Source |
|---|---|---|
| `hideName` | boolean | `hideName` |
| `clientIsolationEnabled` | boolean | `clientIsolationEnabled` |
| `clientFilter.action`, `clientFilter.macAddresses` | string, array | `clientFilteringPolicy.action`, `.macAddressFilter` |
| `security.pmfMode` | string | `securityConfiguration.pmfMode` |
| `security.fastRoamingEnabled`, `security.wpa3FastRoamingEnabled` | boolean | same names |
| `security.groupRekeyIntervalSeconds` | integer | same name |
| `security.securityMode` | string | WPA3 enterprise only |
| `security.saeConfiguration` | object | WPA3 personal variants; fields as declared in the contract |
| `security.encryption` | string | OPEN only |
| `security.radiusProfileId`, `security.radiusNasIdType`, `security.radiusMacAddressFormat` | string | `securityConfiguration.radiusConfiguration.*` |
| `security.radiusNasIdSource` | string | `…radiusConfiguration.nasId.source`, DERIVED only |
| `security.radiusNasIdValue` | string | `…radiusConfiguration.nasId.value`, USER_DEFINED only |
| `bandSteeringEnabled`, `bssTransitionEnabled`, `mloEnabled`, `arpProxyEnabled`, `advertiseDeviceName`, `uapsdEnabled`, `multicastToUnicastConversionEnabled` | boolean | same names (STANDARD only where the contract says so) |
| `multicastFilterAction` | string | `multicastFilteringPolicy.action` |
| `mdnsProxyMode` | string | `mdnsProxyConfiguration.mode` |
| `basicDataRateKbps` | object | `basicDataRateKbpsByFrequencyGHz` |
| `blackoutSchedule` | array | `blackoutScheduleConfiguration.days[]`: `day`, `type`, and time range fields |

Never declared: `securityConfiguration.passphrase`, `securityConfiguration.presharedKeys`.

### 2.8 Firewall zone, firewall policy, policy order

| Entity | Fields |
|---|---|
| Firewall zone | `id`, `name`, `networkIds[]`, `origin` |
| Firewall policy | `id`, `name`, `description`, `enabled`, `index`, `actionType` (`action.type`), `sourceZoneId`, `destinationZoneId`, `sourceTrafficFilter`, `destinationTrafficFilter`, `ipVersion` (`ipProtocolScope.ipVersion`), `connectionStates[]`, `ipsecFilter`, `loggingEnabled`, `origin` |
| Policy order | `sourceZoneId`, `destinationZoneId`, `beforeSystemDefined[]`, `afterSystemDefined[]` (policy UUIDs) |

`sourceTrafficFilter` and `destinationTrafficFilter` are discriminated unions in the API. The
implementation declares each variant's fields explicitly from the contract. The secret-name schema test (research R8) covers
these nested fields too.

### 2.9 ACL rule, ACL order

| Entity | Fields |
|---|---|
| ACL rule | `id`, `type`, `name`, `description`, `enabled`, `action` (ALLOW or BLOCK), `index`, `sourceFilter`, `destinationFilter`, `enforcingDeviceIds[]`, `protocols[]` (from `protocolFilter`, TCP or UDP; IPV4 only; absent means all protocols), `networkId` (from `networkIdFilter`; MAC only), `origin` |
| ACL order | `orderedAclRuleIds[]` |

`sourceFilter` and `destinationFilter` follow the same rule as firewall traffic filters.

### 2.10 DNS policy

`id`, `type`, `enabled`, `domain`, `origin`, and the value fields of each type: `ipv4Address`,
`ipv6Address`, `targetDomain`, `mailServerDomain`, `text`, `serverDomain`, `ipAddress`,
`ttlSeconds`, `priority`, `service`, `protocol`, `port`, `weight`.

### 2.11 VPN server, site-to-site VPN tunnel, WAN

| Entity | Fields |
|---|---|
| VPN server | `id`, `type`, `name`, `enabled`, `origin` |
| Site-to-site VPN tunnel | `id`, `type`, `name`, `origin` |
| WAN | `id`, `name` |

The overview objects for VPN servers and tunnels contain no keys. The server does not call
detail endpoints for them.

### 2.12 Tool error

| Field | Type | Values |
|---|---|---|
| `category` | string | `configuration`, `connection`, `authentication`, `authorization`, `validation`, `not_found`, `unsupported`, `controller_error` |
| `message` | string | Short text written by the server. Never contains controller response text, secrets, or stack traces. |

`configuration` is an addition to the FR-033 list. It covers a missing or invalid local
configuration or secret store state, which none of the FR-033 categories describes.
