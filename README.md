# SSH Menu (sshm)

<img src="assets/sshm.png" alt="SSH Menu logo" width="96" height="96">

[![Build](https://github.com/arthurwdev/lab4app-ssh-menu/actions/workflows/build.yml/badge.svg)](https://github.com/arthurwdev/lab4app-ssh-menu/actions/workflows/build.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)

An interactive terminal menu for connecting to hosts defined in your `~/.ssh/config`. Pick a host with the arrow keys, press Enter, and `sshm` runs `ssh <alias>` for you.

## Features

- Reads `~/.ssh/config`, following `Include` directives.
- Header shows the app name, version, and the current user/hostname.
- Table columns: alias, description, user, hostname, key usage, VPN.
- Description, folder and VPN info are read from comments inside each `Host` block.
- Hosts are grouped by folder and sorted alphabetically.
- Arrow keys to navigate, PgUp/PgDn to jump between folders, Enter to connect, Esc to quit without connecting.
- Shows which host it is connecting to, with a 5-second timeout per attempt and up to 5 attempts.

## Comment conventions

Add these comments inside a `Host` block to enrich its row in the menu:

```
Host myserver
    # Description Short description of this host
    # Folder: Production
    # VPN: true
    # VPN Name: Company VPN
    HostName 10.0.0.1
    User admin
    IdentityFile ~/.ssh/keys/myserver.pem
```

- `# Description ...` — shown in the DESCRIPTION column. The colon is optional.
- `# Folder: ...` — groups the host under this folder in the menu. Hosts without a folder are listed under `Others`, always the last folder. If no host has a folder, the menu shows a flat list.
- `# VPN: true` — marks the host as requiring a VPN.
- `# VPN Name: ...` — free-text VPN name; also implies `VPN: true` on its own.
- The KEY column is filled in automatically whenever `IdentityFile` is set, whether directly on the host or inherited from a wildcard block such as `Host *`.

## Download

Prebuilt binaries for Windows and Linux (amd64) are published on the [Releases](https://github.com/arthurwdev/lab4app-ssh-menu/releases) page for every `v*` tag, alongside a `checksums.txt`.

## Install / Build

Requires Go 1.25+.

```
go build -o sshm ./cmd/sshm
```

The Windows build embeds `assets/sshm.ico` as the executable's icon automatically — see [CLAUDE.md](CLAUDE.md#windows-icon-pipeline) if you need to regenerate it after changing the logo.

## Usage

```
sshm
sshm --config /path/to/config
```

- `↑`/`↓` (or `k`/`j`): move the selection (wraps around at the ends)
- `PgDn` / `PgUp`: go to the first host of the next / previous folder (wraps around at the ends)
- `Enter`: connect — runs `ssh <alias>`
- `Esc` / `Ctrl+C`: quit without connecting

Folders are sorted alphabetically (`Others` last), and hosts are sorted alphabetically inside each folder. The selection never stops on a folder line.

### Connecting

After you press Enter, `sshm` prints a line with the host it is connecting to:

```
Connecting to homelab-server (arthur@192.168.0.100)...
```

Each attempt runs `ssh -o ConnectTimeout=5 -o ConnectionAttempts=1 <alias>`. If the connection times out, the line is updated to show the retry (`(retrying 2/5)`), up to 5 attempts. Other errors (host name not found, connection refused, access denied, host key check failed) are not retried. When the connection fails, `sshm` prints the reason and, for hosts marked with a VPN, a reminder to check that the VPN is connected.

## Parsing notes

- Wildcard `Host` patterns (e.g. `Host *`, `Host bastion-*`) are never shown as selectable rows. They only supply inherited values (`HostName`, `User`, `IdentityFile`, ...) to the literal hosts that match them.
- Value precedence follows OpenSSH's own rule: the first value found for each setting wins, so host-specific blocks should come before generic `Host *` blocks in the config file.
- `Match` blocks are not supported.

## Project layout

```
cmd/sshm/             entry point
internal/sshconfig/   SSH config parser
internal/ui/          terminal UI (bubbletea)
internal/connect/     runs ssh, status line, timeout and retries
internal/sysinfo/     hostname/user lookup for the header
tools/genicon/        generates assets/sshm.ico from assets/sshm.png
```

## Testing

```
go test ./...
```

## License

Licensed under the [GNU General Public License v3.0](LICENSE).

You are free to use, share, and modify `sshm`, for personal or commercial purposes, at no cost. If you distribute it or a modified version, you must keep it under the same license (GPLv3) and provide the source code — it cannot be turned into closed-source or paid software. Forks should keep clear attribution to the original project and avoid presenting themselves as the official `sshm`.
