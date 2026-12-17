#!/bin/sh
# Sourced by package.sh after VERSION validation. The installer leaves naming
# to nFPM; only published assets need names suitable for GitHub and SHA256SUMS.
: "${VERSION:?}"
linux_arches='amd64 arm64'

# nFPM normalizes short versions and replaces hyphens within a prerelease
# with underscores for RPM and Arch. Only DEB and RPM use ~ for ordering.
base=${VERSION%%-*}
case $base in
    *.*.*) ;;
    *.*) base=$base.0 ;;
    *) base=$base.0.0 ;;
esac
deb_version=$base
rpm_version=$base
arch_version=$base
epoch=
case $VERSION in
    *-*)
        pre=${VERSION#*-}
        deb_version=$base~$pre
        pre=$(printf '%s' "$pre" | tr '-' '_')
        rpm_version=$base~$pre
        arch_version=$base$pre
        epoch=0:
        ;;
esac

archive_name() {
    printf 'welcome_%s_%s_%s.tar.gz\n' "$VERSION" "$1" "$2"
}

native_arch() {
    case $1 in
        amd64) echo x86_64 ;;
        arm64) echo aarch64 ;;
        *) echo "Unsupported package architecture: $1" >&2; exit 1 ;;
    esac
}

package_name() {
    case $1 in
        deb) printf 'welcome_%s-1_%s.deb\n' "$deb_version" "$2" | tr '~' '-' ;;
        rpm) printf 'welcome-%s-1.%s.rpm\n' "$rpm_version" "$(native_arch "$2")" | tr '~' '-' ;;
        archlinux) printf 'welcome-%s-1-%s.pkg.tar.zst\n' "$arch_version" "$(native_arch "$2")" ;;
        *) echo "Unsupported package format: $1" >&2; exit 1 ;;
    esac
}

release_assets() {
    # shellcheck disable=SC2086
    for arch in $linux_arches; do
        archive_name linux "$arch"
        for format in deb rpm archlinux; do package_name "$format" "$arch"; done
    done
    for os in freebsd openbsd netbsd dragonfly solaris illumos; do archive_name "$os" amd64; done
    archive_name aix ppc64
    archive_name darwin amd64
    archive_name darwin arm64
    # Both macOS 15 runners use Sequoia. Homebrew omits the Intel prefix.
    for tag in sequoia arm64_sequoia; do printf 'welcome--%s.%s.bottle.tar.gz\n' "$VERSION" "$tag"; done
}

verify_assets() (
    cd "$1" || exit 1
    expected=$(release_assets)
    count=0
    # shellcheck disable=SC2086
    for file in $expected; do
        if [ ! -f "$file" ] || [ ! -s "$file" ] || [ -L "$file" ]; then
            echo "Missing or invalid release asset: $file" >&2
            exit 1
        fi
        count=$((count + 1))
    done
    # A downloaded release can already include the generated checksum file.
    if [ -f SHA256SUMS ]; then count=$((count + 1)); fi
    set -- *
    if [ "$#" -ne "$count" ]; then
        echo 'Unexpected release assets:' >&2
        printf '%s\n' "$@" | grep -Fxv -e "$expected" -e SHA256SUMS >&2
        exit 1
    fi
)

# Inspect what the package managers will see, not just the published names.
# These tools are required only on the Linux assembly host.
verify_linux() (
    cd "$1" || exit 1
    # shellcheck disable=SC2086
    for arch in $linux_arches; do
        native=$(native_arch "$arch")
        deb=$(package_name deb "$arch")
        rpm=$(package_name rpm "$arch")
        pkg=$(package_name archlinux "$arch")
        check_field "$deb" "$(dpkg-deb -f "$deb" Version)" "$deb_version-1"
        check_field "$deb" "$(dpkg-deb -f "$deb" Architecture)" "$arch"
        check_field "$rpm" "$(rpm -qp --qf '%{VERSION}-%{RELEASE} %{ARCH}' "$rpm")" "$rpm_version-1 $native"
        info=$(tar --zstd -xOf "$pkg" .PKGINFO)
        check_field "$pkg" "$(printf '%s\n' "$info" | sed -n 's/^pkgver = //p')" "$epoch$arch_version-1"
        check_field "$pkg" "$(printf '%s\n' "$info" | sed -n 's/^arch = //p')" "$native"
    done
)

check_field() {
    if [ "$2" != "$3" ]; then
        echo "$1: got '$2', expected '$3'" >&2
        exit 1
    fi
}
