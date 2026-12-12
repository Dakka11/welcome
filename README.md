# welcome

`welcome` prints a terminal greeting with a configurable banner, a snapshot of your machine, and a short developer quote. It runs once and exits. The Go binary includes its fonts and uses native system APIs and files instead of invoking `fastfetch`, `ps`, `date`, or other commands.

A compact view, excerpted from a 70-column terminal with color disabled:

```text
            ▄▄▄             █                         ▀
          ▄▀   ▀  ▄▄▄    ▄▄▄█   ▄▄▄           ▄▄▄   ▄▄▄
          █      █▀ ▀█  █▀ ▀█  █▀  █         ▀   █    █
          █      █   █  █   █  █▀▀▀▀         ▄▀▀▀█    █
           ▀▄▄▄▀ ▀█▄█▀  ▀█▄██  ▀█▄▄▀    █    ▀▄▄▀█  ▄▄█▄▄

│  CPU Use:                         ┌ ███░░░░░             41.2%   │
│  Memory:                          ├ ███████░  20.5/24 GB · 85%   │
│  Disk (/):                        └ ███████░ 753.61/926.35 GiB   │
│  Thermal:   Nominal                                              │
```

## Quick start

Use Go 1.22 or newer and a GitHub account with access to this repository. The first build downloads the modules listed in [go.mod](go.mod). No C compiler is required.

```sh
git clone https://github.com/Dakka11/welcome.git
cd welcome
CGO_ENABLED=0 go build -trimpath -o welcome .
WELCOME_OFFLINE=1 ./welcome
```

The last command skips public network lookups. **Running `./welcome` without that override enables public lookups by default.** See [Network and privacy](#network-and-privacy) before adding it to your shell startup file.

To install for your user, run `CGO_ENABLED=0 go install .` from the checkout. Add `go env GOBIN`’s output to `PATH`; if it is empty, use `$(go env GOPATH)/bin`. To install a prebuilt file with Homebrew, APT, or DNF, see [Native packages](#native-packages).

## Use it in a shell

Run `welcome` without arguments. For an offline greeting in interactive Bash or Zsh sessions, add this to `~/.bashrc` or `~/.zshrc` after setting up `PATH`:

```sh
if [ -t 1 ] && command -v welcome >/dev/null 2>&1; then
    WELCOME_OFFLINE=1 command welcome
fi
```

If an older `welcome` alias or function runs instead, check `type welcome`. Use `command welcome` to bypass it or remove the old definition from your shell configuration.

In a capable terminal, `welcome` clears the screen and scrollback before drawing. Redirecting standard output writes plain text without clearing the terminal. `NO_COLOR=1` disables color, not clearing. To preview a narrower layout as plain text:

```sh
COLUMNS=60 WELCOME_OFFLINE=1 ./welcome | less
```

## Configuration

`welcome` reads **one** JSON file. If `WELCOME_CONFIG` is set to a nonempty path, that file is required. Otherwise, it uses the first file it finds:

1. `$XDG_CONFIG_HOME/welcome/config.json`, or `~/.config/welcome/config.json` when `XDG_CONFIG_HOME` is unset or empty.
2. `welcome.json` in the current working directory.

If neither exists, built-in defaults apply. Files must be regular files of at most 64 KiB. Invalid JSON, an invalid banner, or an unreadable selected file causes `welcome` to exit with an error.

For a custom greeting with no public requests, save this as your user configuration:

```json
{
  "banner": "Hello",
  "network": {
    "enabled": false
  }
}
```

Omitted fields keep their defaults. The checked-in [welcome.json](welcome.json) shows all settings.

| Field | Default | Effect |
| --- | --- | --- |
| `banner` | `"Code.ai"` | Nonblank, printable, single-line text. |
| `network.enabled` | `true` | Enables the selected public lookups. Local interfaces are independent. |
| `network.location` | `true` | Shows approximate city, region, country, and time zone when available. |
| `network.ipv4` | `true` | Queries the public IPv4 address. |
| `network.ipv6` | `true` | Queries the public IPv6 address. |
| `network.isp` | `true` | Looks up the provider and autonomous system number for each resolved public address. |

The banner renderer tries the embedded `mono12`, `mono9`, and `future` fonts according to the text and available width. If no font fits or a glyph is missing, it wraps the text instead. Use a UTF-8 terminal with a monospaced font that supports block and box-drawing characters.

## Network and privacy

On a cache miss, `welcome` uses HTTPS to query `api.ipify.org` for IPv4, `api6.ipify.org` for IPv6, and `ipwho.is` for location. Provider lookups send each resolved public address to `ipwho.is`. Location is independent of the IPv4 and IPv6 switches. A VPN or proxy can change the reported results.

Set `WELCOME_OFFLINE=1` to skip all public lookups and their cached rows, even when a configuration file enables them. `WELCOME_OFFLINE=0` does not override `network.enabled: false`. **Offline output can still contain your username, hostname, and local IP addresses.** Redact them before sharing output.

Successful results are cached for 30 minutes under `$XDG_CACHE_HOME/welcome` or the OS user cache directory (`~/Library/Caches/welcome` on macOS, normally `~/.cache/welcome` on Linux). The default cache directory must belong to the current user and be inaccessible to group and others. If it is unsafe or unavailable, lookups run without that cache. After changing networks, cached results may reflect the previous connection until they expire.

Each HTTPS request has a two-second timeout. Independent lookups overlap local probes; each provider query waits for its address. Failed lookups leave the rest of the greeting available. For predictable shell startup on unreliable networks, use offline mode.

## Environment reference

| Variable | Purpose |
| --- | --- |
| `WELCOME_CONFIG` | Select an explicit [configuration file](#configuration). |
| `WELCOME_OFFLINE` | Disable [public lookups](#network-and-privacy) for this invocation. Use `1` or `true`. |
| `WELCOME_GEO_CACHE` | Override the location cache file only. Use a dedicated path in a private directory. |
| `COLUMNS` | Override detected terminal width with a positive integer. Width defaults to 80 if detection fails. |
| `NO_COLOR` | Any nonempty value disables ANSI colors. |
| `LC_ALL`, `LC_TIME`, `LANG` | Select the date locale, in that order. |
| `WELCOME_UPTIME_SECONDS` | Override reported uptime in seconds for a reproducible display. |
| `WELCOME_PROC_ROOT`, `WELCOME_SYS_ROOT`, `WELCOME_OS_RELEASE_FILE` | Override Linux probe sources, normally `/proc`, `/sys`, and `/etc/os-release`. |

## Platform support

The available rows depend on OS support, permissions, and hardware. Missing data is omitted or marked unavailable. CPU sampling, memory, disk, network, and inventory work overlap where possible. A live CPU reading uses two samples roughly 50 ms apart.

| Platform | Build targets | Notes |
| --- | --- | --- |
| macOS | `darwin/arm64`, `darwin/amd64` | Native display, hardware, APFS, and Homebrew information. |
| Linux | `linux/amd64`, `linux/arm64` | Debian and Fedora runtime checks. Package detection covers dpkg, SQLite RPM databases, pacman, and apk. |
| BSD | FreeBSD, OpenBSD, NetBSD, DragonFly BSD on `amd64` | Native system and filesystem statistics. |
| Other Unix | `solaris/amd64`, `illumos/amd64`, `aix/ppc64` | A smaller set of native probes. |

The BSD and other Unix targets have been cross-compiled, not runtime-tested on those operating systems.

## Native packages

The repository contains [packaging recipes](packaging/), not prebuilt packages or a hosted tap. From a checkout, build only the formats you need:

| Command | Output in `dist/` | Build requirements |
| --- | --- | --- |
| `make bottle` | Homebrew bottle for the build host | Go, Make, Homebrew, and no existing `welcome` keg, executable in the Homebrew prefix, or `local/welcome` tap. |
| `make linux-packages` | Debian and RPM packages for AMD64 and ARM64 | Make and a Go toolchain capable of building the pinned nFPM version (Go 1.27.4 or newer, or automatic toolchain selection). |
| `make packages` | Both sets | Both sets of requirements. |

The bottle build temporarily installs and tests the formula, bottles it, and removes the build installation. Linux packaging builds nFPM in a temporary directory. Neither installer replaces your user configuration.

Once the matching package is available, run **one** command from the project root. These examples use the default package version and assume a single matching bottle in `dist/`.

| System | Install | Remove |
| --- | --- | --- |
| Homebrew | `brew install ./dist/welcome--0.1.0.*.bottle.tar.gz` | `brew uninstall welcome` |
| Debian | `sudo apt install ./dist/welcome_0.1.0-1_$(dpkg --print-architecture).deb` | `sudo apt remove welcome` |
| Fedora | `sudo dnf install ./dist/welcome-0.1.0-1.$(uname -m).rpm` | `sudo dnf remove welcome` |

## Development

Run these checks from the repository root:

```sh
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go vet ./...
go test -race ./...
```

The race detector requires a supported host and a C toolchain for the test build only. Network tests use local test servers. To check a different build target without executing it, run `CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 go build -o /dev/null .`.

When reporting an issue, include the OS, architecture, terminal, and column count. Note whether the problem also happens with `WELCOME_OFFLINE=1`. Remove identifying details from configuration and output.

## Licenses

The embedded fonts ship with their [license](fonts/COPYING). Native packages include notices for Go and the bundled dependencies. The project has no separate open-source license for the application code.
