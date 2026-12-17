#!/bin/sh
# Run from a file or via curl. Do not start installation until the functions
# below have been read; stdin may be the script rather than a terminal.
set -eu

fail() {
    printf 'welcome: %s\n' "$*" >&2
    exit 1
}

require() {
    command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

install_brew() {
    require brew
    brew install dakka11/tap/welcome
}

as_root() {
    if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi
}

# Explicit opt-in: a standalone package installation must not silently add a
# signing key to the system or change which repositories it trusts.
install_repository() {
    base=https://dakka11.github.io/welcome
    repo=dakka11-welcome
    key_sha=c2604d493eed52f2018edf15ad9401e42b53be0955d212795fdca7c16d47bed5
    fingerprint=07BA48F14676BBD792D45A0B93904EADC8CA7525
    require curl
    require sha256sum
    if [ "$(id -u)" != 0 ]; then require sudo; fi
    case $1 in
        apt)
            require apt-get
            arch=$(dpkg --print-architecture)
            case $arch in amd64|arm64) ;; *) fail "unsupported APT architecture: $arch" ;; esac
            ;;
        dnf|pacman)
            require "$1"
            arch=$(uname -m)
            case $arch in x86_64|aarch64) ;; *) fail "unsupported architecture: $arch" ;; esac
            ;;
    esac

    tmp=${TMPDIR:-/tmp}
    case $tmp in /*) ;; *) fail 'TMPDIR must be an absolute path' ;; esac
    work=$(mktemp -d "$tmp/welcome-repo.XXXXXXXX")
    trap 'rm -rf "$work"' EXIT
    curl -qfsSL --proto '=https' "$base/welcome.asc" -o "$work/key"
    printf '%s  %s\n' "$key_sha" "$work/key" | sha256sum -c - >/dev/null || fail 'repository key mismatch'
    case $1 in
        apt)
            key=/etc/apt/keyrings/$repo.asc
            list=/etc/apt/sources.list.d/$repo.list
            printf 'deb [arch=%s signed-by=%s] %s/apt/%s/ ./\n' "$arch" "$key" "$base" "$arch" > "$work/list"
            as_root install -Dm644 "$work/key" "$key"
            as_root install -Dm644 "$work/list" "$list"
            as_root apt-get -o Dir::Etc::sourcelist="$list" -o Dir::Etc::sourceparts=- update
            as_root apt-get -o Dir::Etc::sourcelist="$list" -o Dir::Etc::sourceparts=- -y --no-remove install welcome
            ;;
        dnf)
            key=/etc/pki/rpm-gpg/RPM-GPG-KEY-$repo
            cat > "$work/repo" <<EOF
[$repo]
name=Dakka11 welcome
baseurl=$base/rpm/\$basearch/
enabled=1
includepkgs=welcome
gpgkey=file://$key
gpgcheck=1
repo_gpgcheck=1
EOF
            as_root install -Dm644 "$work/key" "$key"
            as_root install -Dm644 "$work/repo" "/etc/yum.repos.d/$repo.repo"
            # DNF 5 leaves an older installed package untouched on "install".
            action=install
            if rpm -q welcome >/dev/null 2>&1; then action=upgrade; fi
            as_root dnf -y --refresh --repo="$repo" "$action" welcome
            ;;
        pacman)
            require pacman-key
            list=/etc/pacman.d/$repo.conf
            cat > "$work/repo" <<EOF
[$repo]
SigLevel = Required
Server = $base/arch/\$arch/
EOF
            # Minimal Arch images may have a public keyring but no local signer.
            as_root pacman-key --init
            as_root pacman-key --add "$work/key"
            as_root pacman-key --lsign-key "$fingerprint"
            as_root install -Dm644 "$work/repo" "$list"
            if ! grep -Fxq "Include = $list" /etc/pacman.conf; then
                printf '\nInclude = %s\n' "$list" | as_root tee -a /etc/pacman.conf >/dev/null
            fi
            # Refresh only this repository. Do not partially refresh Arch's
            # system databases or trigger an unattended full system upgrade.
            printf '[options]\nArchitecture = auto\nInclude = %s\n' "$list" > "$work/pacman.conf"
            as_root pacman --config "$work/pacman.conf" -Sy --needed --noconfirm welcome
            ;;
    esac
}

install_linux() {
    case $1 in
        apt) manager=apt-get; format=deb ;;
        dnf) manager=dnf; format=rpm; require rpm ;;
        pacman) manager=pacman; format=archlinux ;;
    esac
    require "$manager"
    require curl
    require tar
    require go
    uid=$(id -u)
    if [ "$uid" != 0 ]; then require sudo; fi

    tmp=${TMPDIR:-/tmp}
    case $tmp in /*) ;; *) fail 'TMPDIR must be an absolute path' ;; esac
    work=$(mktemp -d "$tmp/welcome-source.XXXXXXXX")
    trap 'rm -rf "$work"' EXIT
    curl -qfLsS --proto '=https' https://codeload.github.com/Dakka11/welcome/tar.gz/refs/heads/main \
        -o "$work/source.tar.gz"
    tar -xzf "$work/source.tar.gz" -C "$work"
    # Build as the invoking user. Only the final package transaction needs root.
    (cd "$work/welcome-main" && GOWORK=off sh packaging/package.sh "$format")
    set -- "$work"/welcome-main/dist/welcome*
    if [ "$#" != 1 ] || [ ! -f "$1" ] || [ -L "$1" ]; then
        fail 'expected one built package'
    fi
    case $manager in
        apt-get) set -- apt-get install -y --no-remove --reinstall "$1" ;;
        dnf)
            pkg=$(rpm -qp "$1")
            action=install
            if rpm -q "$pkg" >/dev/null 2>&1; then action=reinstall; fi
            set -- dnf -y --disablerepo='*' "$action" "$1"
            ;;
        pacman) set -- pacman -U --noconfirm "$1" ;;
    esac
    if [ "$uid" != 0 ]; then set -- sudo "$@"; fi
    "$@"
}

main() {
    repository=false
    if [ "${1:-}" = --repo ]; then
        repository=true
        shift
    fi
    [ "$#" -le 1 ] || fail 'usage: install.sh [--repo] [brew|apt|dnf|pacman]'
    manager=${1:-auto}
    os=$(uname -s)
    if [ "$manager" = auto ]; then
        case $os in
            Darwin) manager=brew ;;
            Linux)
                for cmd in apt-get dnf pacman brew; do
                    if command -v "$cmd" >/dev/null 2>&1; then
                        manager=${cmd%-get}
                        break
                    fi
                done
                ;;
        esac
    fi
    case $manager in
        brew)
            [ "$repository" = false ] || fail '--repo requires apt, dnf or pacman'
            install_brew
            ;;
        apt|dnf|pacman)
            [ "$os" = Linux ] || fail "$manager installation requires Linux"
            if [ "$repository" = true ]; then
                install_repository "$manager"
            else
                install_linux "$manager"
            fi
            ;;
        auto) fail "no supported package manager on $os; see the README for source builds" ;;
        *) fail 'usage: install.sh [--repo] [brew|apt|dnf|pacman]' ;;
    esac
}

main "$@"
