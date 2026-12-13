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

## Install a release without Go

Download the package for your OS and CPU from [GitHub Releases](https://github.com/Dakka11/welcome/releases). Each release includes `SHA256SUMS`. Compare the digest for your file with `shasum -a 256 FILE` on macOS or `sha256sum FILE` on Linux before installing.

- **Homebrew:** `brew install ./FILE.bottle.tar.gz` with a bottle matching your Mac's OS and CPU.
- **Debian / Ubuntu:** `sudo apt install ./FILE.deb`.
- **Fedora:** `sudo dnf install ./FILE.rpm`.
- **Arch Linux:** `sudo pacman -U ./FILE.pkg.tar.zst`.
- **Any [supported target](#platform-support):** download `welcome_VERSION_OS_ARCH.tar.gz`. These archives contain `bin/welcome` and `share/doc/welcome/THIRD-PARTY-NOTICES`. Extract under a prefix you control. For example, from the directory containing just the matching portable archive:

```sh
mkdir -p "$HOME/.local"
tar -xzf welcome_*.tar.gz -C "$HOME/.local"
WELCOME_OFFLINE=1 "$HOME/.local/bin/welcome"
```

Add `$HOME/.local/bin` to `PATH` to call `welcome` directly. The package manager commands above use `FILE` in place of the downloaded filename stem.

## Install from GitHub

Run this as your normal user. It fetches the current `main` branch over HTTPS. No GitHub account or token is needed.

```sh
curl -fsSL https://raw.githubusercontent.com/Dakka11/welcome/main/install.sh | sh
```

The [installer](install.sh) runs code from a moving branch. To inspect it first, download it with `curl -fLO https://raw.githubusercontent.com/Dakka11/welcome/main/install.sh`, review the file, then run `sh install.sh`. To build a specific revision instead, use the [manual build](#build-from-a-checkout) after checking out that revision.

| System | Manager | Requirements |
| --- | --- | --- |
| macOS or Linux with Homebrew | `brew` | Homebrew and Git. The [formula](Formula/welcome.rb) uses Go as a build dependency. |
| Debian or Ubuntu | `apt` | `apt-get`, curl, tar, gzip, Go, and sudo for non-root users. |
| Fedora and compatible RPM systems | `dnf` | DNF, RPM, and the same Linux build tools. |
| Arch Linux | `pacman` | pacman and the same Linux build tools. |

On Linux, the installer checks for `apt-get`, `dnf`, `pacman`, then `brew`. To choose a manager explicitly, replace `| sh` with `| sh -s -- brew`, `| sh -s -- apt`, `| sh -s -- dnf`, or `| sh -s -- pacman`. The Linux package paths build only the host architecture (AMD64 or ARM64). They use an installed `nfpm` or build [nFPM](https://github.com/goreleaser/nfpm) v2.49.2 with Go 1.27.4 or automatic toolchain selection. Only the final package installation uses sudo. Temporary source and build files are removed on exit.

For a Homebrew-only install without piping a script to the shell, register this repository as a tap and install its source formula:

```sh
brew tap dakka11/welcome https://github.com/Dakka11/welcome.git && brew install --HEAD dakka11/welcome/welcome
```

Run `WELCOME_OFFLINE=1 command welcome` to try the greeting without public lookups. **Public lookups are on by default.** See [Network and privacy](#network-and-privacy) before adding it to your shell startup file.

To update Homebrew's source build, use `brew upgrade --fetch-HEAD dakka11/welcome/welcome`. For other managers, run the installer again. Remove it with `brew uninstall welcome`, `sudo apt remove welcome`, `sudo dnf remove welcome`, or `sudo pacman -R welcome`. To remove the Homebrew tap as well, run `brew untap dakka11/welcome`.

## Build from a checkout

Use Go 1.22 or newer. The first build downloads the modules listed in [go.mod](go.mod). No C compiler is required.

```sh
git clone https://github.com/Dakka11/welcome.git
cd welcome
CGO_ENABLED=0 go build -trimpath -o welcome .
WELCOME_OFFLINE=1 ./welcome
```

To install for your user, run `CGO_ENABLED=0 go install .` from the checkout. Add the directory printed by `go env GOBIN` to `PATH`; if it is empty, use `$(go env GOPATH)/bin`. To install a prebuilt file with Homebrew, APT, or DNF, see [Native packages](#native-packages).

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

The banner renderer tries the embedded `mono12`, `mono9`, and `future` fonts according to the text and available width. If no font fits or a glyph is missing, it wraps the text instead. Wrapping and clipping use terminal cells and keep combining marks with their base characters. Use a UTF-8 terminal with a monospaced font that supports block and box-drawing characters.

At a frame width of 82 cells or more (84 terminal columns), the logo appears beside the machine details. Narrower frames place it above them. If a gauge cannot fit beside its readout, only the readout is shown.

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

The [source installer](#install-from-github) uses the same [packaging recipes](packaging/) as local builds. No prebuilt files are committed. From a checkout, build only the formats you need:

| Command | Output in `dist/` | Build requirements |
| --- | --- | --- |
| `make bottle` | Homebrew bottle for the build host | Go, Make, Homebrew, and no existing `welcome` keg, executable in the Homebrew prefix, or `local/welcome` tap. |
| `make linux-packages` | Debian and RPM packages for AMD64 and ARM64 | Make and the [Linux build tools](#install-from-github). |
| `sh packaging/package.sh archlinux` | Arch package for the host architecture | The same Linux build tools. |
| `make packages` | Both sets | Both sets of requirements. |

The bottle build temporarily installs and tests the formula, bottles it, and removes the build installation. Packages leave your user configuration untouched.

Once the matching package is available, run **one** command from the project root. These examples use the default package version and assume a single matching bottle in `dist/`.

| System | Install | Remove |
| --- | --- | --- |
| Homebrew | `brew install ./dist/welcome--0.1.0.*.bottle.tar.gz` | `brew uninstall welcome` |
| Debian | `sudo apt install ./dist/welcome_0.1.0-1_$(dpkg --print-architecture).deb` | `sudo apt remove welcome` |
| Fedora | `sudo dnf install ./dist/welcome-0.1.0-1.$(uname -m).rpm` | `sudo dnf remove welcome` |

## Publish a release

1. Choose a commit containing the [release workflow](.github/workflows/release.yml). Create a GitHub release for a version tag such as `v1.2.3`, `1.2.3`, or `v1.2.3-rc.1`.
2. Publish the release or prerelease. Saving a draft or pushing a tag alone does not start packaging.
3. Follow [Release packages](https://github.com/Dakka11/welcome/actions/workflows/release.yml). The workflow builds the tagged commit with cgo disabled. After every build succeeds, it attaches 11 portable archives, two Homebrew bottles, six Linux packages (DEB, RPM, and Arch for both architectures), and `SHA256SUMS` to that release.

To test before publishing, choose **Run workflow** on the Actions page and supply a package version. This builds the same `release-assets` artifact without creating or changing a release. Rerunning a release-triggered workflow replaces assets with matching filenames. Only the publication job has `contents: write`; no personal access token is required.

To check a downloaded release, put its files in a dedicated directory and run `VERSION=1.2.3 sh packaging/package.sh verify /path/to/assets` from the checkout. Use the version without the leading `v`. This checks the expected filenames and rejects missing, empty or extra packages; still verify the checksums separately. On Linux, `verify-linux` also checks package versions and architectures using `dpkg-deb`, `rpm`, GNU tar and zstd. Prerelease filenames use a hyphen where DEB and RPM metadata use `~` for version ordering.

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
