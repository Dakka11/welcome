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
    brew tap dakka11/welcome https://github.com/Dakka11/welcome.git
    brew install --HEAD dakka11/welcome/welcome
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
    [ "$#" = 1 ] && [ -f "$1" ] && [ ! -L "$1" ] || fail 'expected one built package'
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
    [ "$#" -le 1 ] || fail 'usage: install.sh [brew|apt|dnf|pacman]'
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
        brew) install_brew ;;
        apt|dnf|pacman)
            [ "$os" = Linux ] || fail "$manager installation requires Linux"
            install_linux "$manager"
            ;;
        auto) fail "no supported package manager on $os; see the README for source builds" ;;
        *) fail 'usage: install.sh [brew|apt|dnf|pacman]' ;;
    esac
}

main "$@"
