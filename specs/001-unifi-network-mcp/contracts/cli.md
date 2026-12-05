# Contract: Command-Line Interface

**Feature**: [../spec.md](../spec.md) | **Research**: [../research.md](../research.md) (R3, R6, R12, R13)

Program name: `unifi-mcp`. Flags follow POSIX/GNU style: a short form (`-x`) and a long form
(`--name`), `--name=value` or `--name value`, and `--` ends flag parsing.

```text
unifi-mcp [global flags] <command> [command flags]
```

## Global flags

| Short | Long | Argument | Description |
|---|---|---|---|
| `-h` | `--help` | — | Show help for the program or the command, then exit 0. |
| `-V` | `--version` | — | Show the version, then exit 0. |
| `-c` | `--config` | path | Configuration file. Default `$XDG_CONFIG_HOME/unifi-mcp/config.json`. |

## Commands

### `unifi-mcp serve`

Starts the MCP server on standard input and output. The agent client starts this command. It never
reads from a terminal and never prompts.

| Short | Long | Argument | Description |
|---|---|---|---|
| `-l` | `--log-level` | `debug`, `info`, `warn`, `error` | Log level for standard error. Default `info`. |

Start-up order:

1. Load and check the configuration file (data model §1.1). On failure, exit 1 with a message on
   standard error.
2. Read the API key from the secret store (data model §1.2). On failure, exit 1 with a message on
   standard error.
3. Start the MCP session. Controller errors after this point are tool errors, not exits.

### `unifi-mcp setup`

Interactive. Requires a terminal on standard input; otherwise exits 2 with a message.

| Short | Long | Argument | Description |
|---|---|---|---|
| `-H` | `--host` | host[:port] | Controller host. Prompted when absent. |
| `-s` | `--site` | name | Site name or internal reference. Prompted when the controller has more than one site; the site with internal reference `default` is the default choice. |
| `-p` | `--pin` | `sha256//…` | Public-key pin. Repeat for a second pin (maximum 2). When absent, the presented fingerprint is shown for acceptance. |
| `-y` | `--yes` | — | Accept the current value for each setting that has one, without a prompt. Does not accept a new fingerprint. |

There is no flag for the API key. A command-line argument would be visible in the process list and
in shell history.

Sequence:

1. Load the existing configuration, if any, and show its values. Each prompt offers the current
   value as the default.
2. Get the host.
3. Get the API key with echo off. When a key exists in the secret store for the host, an empty
   answer keeps it.
4. Connect with TLS and capture the leaf certificate without sending an HTTP request.
   - If pins come from `--pin` or the existing configuration: check the certificate against them.
     On mismatch, show both fingerprints and ask whether to replace the pins with the presented
     one (default: no).
   - If there are no pins: show the public-key fingerprint, subject, issuer, `notBefore`, and
     `notAfter`, then ask `Accept this fingerprint? [y/N]`.
5. With the accepted pin, call `GET /v1/info` and `GET /v1/sites`. Show the application version.
   Warn when it is older than 11.0.104.
6. Select the site (research R13).
7. Save: write the API key to the secret store, then write the configuration file atomically.
   Nothing is saved before this step (FR-007).
8. Print the path of the configuration file and an example MCP client entry.

### `unifi-mcp version`

Prints the version, the Go version, and the supported Network API version (11.0.104). Same as
`--version`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success. |
| 1 | Run-time failure (configuration, secret store, connection, operator refused the fingerprint). |
| 2 | Usage error (unknown command or flag, bad flag value, no terminal for `setup`). |

## Output streams

- `serve`: standard output carries only MCP protocol messages. Logs go to standard error.
- `setup`: prompts and results go to standard error, so that standard output stays empty
  (the API key is never printed).
