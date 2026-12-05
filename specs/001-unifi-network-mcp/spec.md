# Feature Specification: UniFi Network MCP Server

**Feature Branch**: `001-unifi-network-mcp` (no branch hook configured; work is on `master`)

**Created**: 2026-12-04

**Status**: Draft

**Input**: User description: "Build a MCP for AI agents to interact with the API of the Network application on a Unifi Dream Machine Pro."

## Clarifications

### Session 2026-12-04

- Q: Which write operations are in scope for the first release? → A: None. The release is
  read-only.
- Q: Which credential type? → A: API key, with the official Network application API only.
- Q: How do agents reach the server? → A: Local process only, through standard input and output.
- Q: Which data does the official API provide? → A: As described in
  [contracts/unifi-network-api-11.0.104.json](contracts/unifi-network-api-11.0.104.json). The
  scope of this spec matches that description. Data that it does not provide is deferred.
- Q: How is the API key sent? → A: In the `X-API-KEY` request header. The API base path on the
  console is `/proxy/network/integration` (source: the Network application's integrated API
  documentation).
- Q: How does the server trust the console's TLS certificate? → A: It always pins the certificate
  by fingerprint, also when a trusted CA issued the certificate. The operator gives the fingerprint
  in the connection configuration, or accepts and saves it on first connection.
- Q: Does the pin match the whole certificate or only its public key? → A: The public key
  (SHA-256 of the SubjectPublicKeyInfo). The operator can configure up to two pins for key
  rotation.
- Q: Does tool output contain only defined fields, or all controller fields minus secrets? → A:
  Only defined fields. Each tool returns only the fields in its output schema; the server drops
  unknown fields.
- Q: How does a lookup by name match? → A: Case-insensitive partial match: every item whose name
  contains the search text.
- Q: How does the operator accept a fingerprint and configure the connection? → A: Through a
  dedicated setup command that the operator runs in a terminal. The MCP server process itself does
  not prompt.
- Q: Where is the API key stored? → A: In the operator's secret store, through the freedesktop.org
  Secret Service API (`org.freedesktop.secrets` over D-Bus), so the operator can use any compatible
  implementation. Linux only for the first release; other platforms are deferred.

## User Scenarios & Testing *(mandatory)*

The primary actor is an **AI agent** that acts for a **network operator** (the person who owns and
administers the UniFi Dream Machine Pro). The operator installs and configures the server. The
agent calls the server's tools to answer questions about the network. The server is read-only: it
does not change network state.

### User Story 1 - Network inventory and status (Priority: P1)

An operator asks the agent questions such as "What is connected to my network right now?", "Which
access point is my laptop on?", or "Are all my devices online and up to date?". The agent uses the
server to get the list of UniFi devices (gateway, switches, access points) and connected clients,
with their current state, and answers from that data.

**Why this priority**: Read access to inventory and status is the most frequent need and is safe.
It is a usable product without any other story.

**Independent Test**: Connect the server to a controller (or a faked controller), ask the agent to
list devices and clients, and compare the results with the controller's own UI.

**Acceptance Scenarios**:

1. **Given** a configured server and a reachable controller, **When** the agent requests the device
   list, **Then** the server returns each adopted device with ID, name, model, IP address, MAC
   address, state, firmware version, and firmware-update availability.
2. **Given** clients connected to the network, **When** the agent requests the client list, **Then**
   the server returns each active client with ID, name, MAC address, IP address, connection type
   (wired, wireless, VPN, or Teleport), uplink device, and time connected.
3. **Given** a known MAC address, IP address, or name, **When** the agent requests one client or
   device, **Then** the server returns all matching items (FR-011a) or a clear "not found" result.
4. **Given** the controller is reachable, **When** the agent requests a site summary, **Then** the
   server returns the counts of devices by state, the list of devices that have a firmware update
   available, the list of configured WANs, and the count of active clients by connection type.
5. **Given** a client with an IP address inside a configured network's subnet, **When** the agent
   requests that client, **Then** the server MAY include the network that the server derives from
   the IP address and subnet, marked as derived. *(Optional enhancement.)*

---

### User Story 2 - Configuration inspection (Priority: P2)

An operator asks the agent to explain or audit the network configuration, for example "Which VLANs
do I have and which SSIDs use them?" or "Which firewall policies allow traffic from the guest zone
to the internal zone?". The agent uses the server to read the configuration and reasons about it.

**Why this priority**: Configuration review is the second most common need and is still read-only.

**Independent Test**: Request each configuration category and compare it with the controller UI.

**Acceptance Scenarios**:

1. **Given** a configured server, **When** the agent requests networks, **Then** the server returns
   each network with name, management type, VLAN ID, enabled state, and, where the network has
   them, subnet and DHCP settings.
2. **Given** a configured server, **When** the agent requests wireless networks, **Then** the server
   returns each SSID with name, security type, bands, associated network, and enabled state, and
   does not return passphrases or pre-shared keys.
3. **Given** a configured server, **When** the agent requests firewall zones, firewall policies (with
   their order), ACL rules (with their order), DNS policies, VPN servers, site-to-site VPN tunnels,
   or WANs, **Then** the server returns them in a structured form without secrets.

---

### User Story 3 - Device health (Priority: P3)

An operator asks "Is my gateway overloaded?" or "Which access point has the most radio retries?".
The agent uses the server to read the latest statistics for each device.

**Why this priority**: Health data adds value on top of inventory but is needed less often.

**Independent Test**: Request statistics for each device type and compare the values with the
controller UI.

**Acceptance Scenarios**:

1. **Given** an adopted device, **When** the agent requests its latest statistics, **Then** the
   server returns uptime, CPU use, memory use, load averages, uplink receive and transmit rates,
   and last heartbeat time.
2. **Given** an access point, **When** the agent requests its latest statistics, **Then** the server
   also returns the transmit retry percentage for each radio.
3. **Given** a device that does not report a statistic, **When** the agent requests statistics,
   **Then** the server omits that statistic and does not return a zero or placeholder value.

---

### Edge Cases

- The controller is unreachable, times out, or returns a server error: the server returns a clear
  error within the timeout and does not retry without limit.
- The API key is wrong, revoked, or lacks permission: the server returns an authentication or
  authorization error that does not contain the key.
- The controller presents a certificate whose public key does not match a pin (for example, after
  a key change or during an interception attempt): the server refuses the connection
  and returns an error that shows the expected and presented fingerprints. The server does not
  replace the pin automatically.
- The agent client starts the server and no pin is configured: the server refuses all controller
  calls and returns an error that tells the operator to run the setup command.
- The operator refuses the presented fingerprint during setup: the setup command saves no
  fingerprint and ends without a usable configuration.
- No Secret Service provider is available on the D-Bus session bus, or the collection that holds
  the key is locked: the server returns an error that tells the operator to start or unlock the
  secret store. The setup command fails the same way and saves nothing.
- The secret store has no API key item for the configured controller: the server returns an
  error that tells the operator to run the setup command.
- The setup command runs when a configuration already exists: it shows the current values and
  changes only the values that the operator confirms.
- The controller runs a Network application version older than 11.0.104 and does not support a
  requested operation: the server returns an "unsupported" error and not a partial or incorrect
  result.
- A list is very large (for example, more than 500 clients): the server returns a limited page and
  tells the agent how to get more.
- A lookup by name matches more than one item: the server returns all matches, subject to the
  result limit in FR-031.
- Controller data contains secrets (Wi-Fi passphrases and pre-shared keys, VPN keys, RADIUS
  secrets): no output schema includes these fields, so the server never returns them.
- A newer Network application version adds fields to a response: the server drops them, and the
  tool output does not change.
- The agent sends arguments that do not match the tool schema: the server rejects them before it
  contacts the controller.

## Requirements *(mandatory)*

### Functional Requirements

**Connection and credentials**

- **FR-001**: The server MUST connect to one UniFi Network application instance on a UniFi Dream
  Machine Pro, identified by a host address that the operator configures.
- **FR-002**: The server MUST authenticate with an API key issued by the Network application, and
  MUST use only the official, documented Network application API. The server MUST send the key in
  the `X-API-KEY` request header to the API under `/proxy/network/integration` on the console. The
  server MUST NOT use username/password login or undocumented internal endpoints.
- **FR-003**: The server MUST load the API key from the operator's secret store through the
  freedesktop.org Secret Service API (`org.freedesktop.secrets` over the D-Bus session bus). The
  server MUST NOT read the API key from files, environment variables, or tool arguments, and MUST
  NOT write it to disk.
- **FR-004**: The server MUST pin the controller's TLS certificate by the SHA-256 fingerprint of its
  public key (SubjectPublicKeyInfo). The operator MUST be able to configure one or two pins; the
  server accepts a certificate whose public key matches any configured pin. The server MUST refuse
  every connection whose certificate does not match a pin, also when a trusted CA issued the
  certificate. The server MUST NOT connect without a pin, and MUST NOT provide a
  setting that turns certificate checking off.
- **FR-004a**: The operator MUST be able to give the fingerprints in the connection configuration.
  The server MUST reject a configuration with more than two pins or with a value that is not a
  SHA-256 fingerprint.
- **FR-004b**: When no fingerprint is given, the setup command (FR-007) MUST connect to the
  controller, show the presented public-key fingerprint and certificate details (subject, issuer,
  validity dates) to the operator, and ask the operator to accept it. On acceptance, the setup
  command MUST save the fingerprint in the connection configuration. The MCP server process MUST
  NOT prompt for or accept fingerprints, so the agent cannot accept a fingerprint for the operator.
- **FR-005**: The setup command MUST let the operator select a UniFi site, and MUST offer the site
  whose internal reference is `default` as the default choice. The server uses the selected site.
- **FR-006**: The server MUST run as a local process that the agent client starts, and MUST
  communicate with the agent only through that process's standard input and output. The server
  MUST NOT open a listening network port.
- **FR-007**: The product MUST include a setup command that the operator runs in a terminal. The
  setup command MUST prompt for the host, site, API key, and pins (or accept a presented
  fingerprint per FR-004b), and MUST test the connection with a read request before it saves
  anything. The setup command MUST save the API key in the secret store (FR-003) and the other
  settings in a configuration file. The setup command MUST NOT show the API key on screen while
  the operator types it. The configuration file MUST be readable and writable only by the
  operator's account and MUST NOT contain the API key.

**Read operations**

- **FR-010**: The server MUST provide tools to list and get devices, with the fields in User Story 1,
  scenario 1.
- **FR-011**: The server MUST provide tools to list and get active clients, with the fields in User
  Story 1, scenario 2, and MUST support lookup by MAC address, IP address, or name.
- **FR-011a**: A lookup by name MUST return every client or device whose name contains the search
  text, ignoring letter case. A lookup by MAC address MUST ignore letter case and separator style
  (colon, hyphen, or none). A lookup by IP address MUST match the exact address.
- **FR-012**: The server MUST provide a site summary tool with the content in User Story 1,
  scenario 4.
- **FR-013**: The server MUST provide tools to read networks, wireless networks, firewall zones,
  firewall policies and their order, ACL rules and their order, DNS policies, VPN servers,
  site-to-site VPN tunnels, and WANs.
- **FR-014**: The server MUST provide a tool to read the latest statistics for a device, with the
  fields in User Story 3.
- **FR-015**: The server MAY derive a client's network from its IP address and the configured
  subnets. A derived value MUST be marked as derived.
- **FR-016**: The source of truth for available data is the official UniFi Network API, version
  11.0.104 or later, as described in
  [contracts/unifi-network-api-11.0.104.json](contracts/unifi-network-api-11.0.104.json). The server
  MUST NOT serve data that this API does not provide by other means.

**Read-only operation**

- **FR-020**: The server MUST NOT offer any tool that changes state on the controller.
- **FR-021**: The server MUST send only read requests to the controller, although the API also
  provides create, update, delete, and action operations. Automated tests MUST confirm that no tool
  call causes any other request.

**Output and errors**

- **FR-030**: Tool output MUST be structured, consistent across tools, and documented in each tool's
  description.
- **FR-030a**: Each tool MUST return only the fields defined in its output schema. The server MUST
  drop every controller field that the schema does not define, and MUST NOT provide a setting that
  passes undefined fields through.
- **FR-031**: List tools MUST limit result size by default and MUST support paging or filters so an
  agent can get the remaining items.
- **FR-032**: Tool output MUST NOT contain secrets, including the API key, Wi-Fi passphrases and
  pre-shared keys, VPN keys, and RADIUS secrets. No output schema may define a secret field.
- **FR-033**: Errors MUST state the category (configuration, connection, authentication,
  authorization, validation, not found, unsupported, controller error) and a short reason, and MUST NOT contain secrets, stack
  traces, or raw controller responses.
- **FR-034**: Every call to the controller MUST have a timeout. Retries MUST be bounded.
- **FR-035**: The server MUST validate all tool arguments and all controller responses against an
  explicit schema before use.

### Key Entities

- **Controller connection**: The configured target (host, site, one or two pinned public-key
  fingerprints). The API key is stored separately in the secret store and is linked to the
  connection by the controller host.
- **Device**: A UniFi network device adopted by the controller (gateway, switch, access point).
  Attributes: ID, name, model, MAC, IP, state, firmware version, firmware-update availability,
  uplink device.
- **Device statistics**: The latest health values for one device: uptime, CPU use, memory use, load
  averages, uplink rates, radio retry percentages, heartbeat times.
- **Client**: An endpoint connected to the network. Attributes: ID, MAC, IP, name, connection type,
  uplink device, connected time. Optional derived attribute: network.
- **Network**: A LAN or VLAN definition. Attributes: name, management type, VLAN ID, enabled state,
  subnet, DHCP settings.
- **Wireless network**: An SSID. Attributes: name, security type, bands, network, enabled state,
  and detail settings (security options, client isolation, hidden state, client MAC filter, radio
  and multicast options). Passphrases and pre-shared keys are never part of the output.
- **Firewall zone / firewall policy / ACL rule / DNS policy**: Configuration items that control
  traffic and name resolution. Policies and ACL rules have an order.
- **VPN server / site-to-site VPN tunnel / WAN**: Configuration items for external connectivity.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An agent can answer each of these questions with at most two tool calls: "What is
  connected right now?", "Which access point is client X on?", "Which devices need a firmware
  update?", "Which VLAN does SSID Y use?".
- **SC-002**: On a network with up to 50 devices and 500 clients, each read tool returns a result in
  less than 5 seconds.
- **SC-003**: Automated tests confirm that no tool output, error, or log line contains a configured
  credential or a known secret field value.
- **SC-004**: Automated tests confirm that no tool call can cause a state-changing request to the
  controller.
- **SC-005**: 100% of tools have a description, an input schema, and contract tests for input and
  output shape.
- **SC-006**: The data that the server returns for devices, clients, and networks agrees with the
  controller UI for 100% of items in a manual spot check of at least 20 items.
- **SC-007**: Automated tests confirm that the server refuses 100% of connections to a controller
  whose certificate public key does not match a configured pin, including certificates that a
  trusted CA issued, and accepts a certificate that matches either of two configured pins.
- **SC-008**: An operator who has an API key can complete the setup command, including fingerprint
  acceptance, in less than 5 minutes.

## Assumptions

- The first release supports Linux only, with a desktop session that provides a Secret Service
  implementation (for example, GNOME Keyring or KeePassXC). Other platforms and their secret
  stores are deferred.
- Environments without a D-Bus session bus and a Secret Service provider (for example, plain SSH
  sessions or containers) are not supported. The server provides no other way to supply the API
  key.
- The target is a UniFi Dream Machine Pro that runs Network application version 11.0.104 or later.
  Other UniFi OS consoles may work but are not tested.
- One controller and one site are typical. Multi-controller support is out of scope for this
  release. Possible future enhancement: an operator who manages several sites on different
  controllers configures all of them in one server, and tools take a controller selector. The
  Secret Service item is already keyed by `host`, so each controller can keep its own API key.
- The operator is a single trusted administrator; multi-user access control in the server is out of
  scope.
- UniFi Protect, Access, Talk, and other UniFi OS applications are out of scope.
- Controller administration (UniFi OS users, backups, firmware upgrade execution, factory reset) is
  out of scope.
- Changes to network state (block client, restart device, configuration edits) are out of scope for
  this release.
- Access from remote agents over the network is out of scope for this release.
- The operator creates the API key under an administrator account with the least privilege that
  the Network application allows for read access.
- These items are deferred until the official API provides them: events, alarms, per-client
  traffic statistics, port forwards, fixed-IP (DHCP reservation) assignments, client hostname, and
  client switch port.
- Tests use a faked controller; optional live tests against a real controller are opt-in.
