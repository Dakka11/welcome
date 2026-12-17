#!/bin/sh
set -eu

export VERSION="${VERSION-0.2.0}"
# VERSION goes into archive names, package metadata and the Homebrew formula.
if [ "${1:-}" = stage ] && [ "$VERSION" = dev ]; then
    :
else
    case $VERSION in
        ''|*[!0-9A-Za-z.-]*) echo 'Invalid package version' >&2; exit 1 ;;
    esac
    if ! printf '%s\n' "$VERSION" | grep -Eq '^[0-9]+(\.[0-9]+)*(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$'; then
        echo 'Expected a version such as 0.1.0 or 0.1.0-rc.1' >&2
        exit 1
    fi
fi
umask 022
case $1 in
    release|verify|verify-linux)
        # shellcheck source=packaging/release.sh
        . ./packaging/release.sh
        case $1 in
            verify) verify_assets "${2:-dist}"; exit ;;
            verify-linux) verify_linux "${2:-dist}"; exit ;;
        esac
        ;;
esac
mkdir -p dist
work=$(mktemp -d "${TMPDIR:-/tmp}/welcome.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
export CGO_ENABLED=0 PAYLOAD="$work/payload"
release=
mkdir "$PAYLOAD"

# Ship only the binary and the licenses of the code and fonts it embeds.
# In particular, never package the user's working-directory welcome.json.
build() {
    export GOOS="$1" GOARCH="$2"
    go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$VERSION" -o "$PAYLOAD/welcome" .
    go list -mod=readonly -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . > "$work/modules"
    sort -u "$work/modules" > "$work/deps"
    goroot=$(go env GOROOT)
    # Homebrew stores Go's license at the keg root, above libexec.
    if [ ! -f "$goroot/LICENSE" ]; then goroot=$goroot/..; fi
    {
        printf 'welcome\n'
        cat LICENSE
        printf '\nEmbedded fonts\n'
        cat fonts/COPYING
        printf '\nGo\n'
        cat "$goroot/LICENSE"
        while read -r name dir; do
            [ -n "$name" ] || continue
            printf '\n%s\n' "$name"
            found=false
            for lic in "$dir"/LICENSE* "$dir"/COPYING*; do
                if [ -f "$lic" ]; then
                    cat "$lic"
                    found=true
                fi
            done
            [ "$found" = true ] || { echo "Missing license file in $dir" >&2; exit 1; }
            if [ -f "$dir/NOTICE" ]; then cat "$dir/NOTICE"; fi
        done < "$work/deps"
    } > "$PAYLOAD/THIRD-PARTY-NOTICES"
}

# A portable package extracts directly under a chosen installation prefix.
archive() {
    tree=$work/tree
    file=dist/$(archive_name "$GOOS" "$GOARCH")
    mkdir -p "$tree/bin" "$tree/share/doc/welcome"
    mv "$PAYLOAD/welcome" "$tree/bin/"
    mv "$PAYLOAD/THIRD-PARTY-NOTICES" "$tree/share/doc/welcome/"
    COPYFILE_DISABLE=1 tar -czf "$file" -C "$tree" bin/welcome share/doc/welcome/THIRD-PARTY-NOTICES
    tar -tzf "$file" > "$work/members"
    printf '%s\n' bin/welcome share/doc/welcome/THIRD-PARTY-NOTICES | diff -u - "$work/members"
}

# The release matrix and the source installer use the same package metadata.
# A source install only needs one host architecture and one package format.
linux_packages() {
    arches=$1
    shift
    root=$PWD
    nfpm=$(command -v nfpm || true)
    if [ -z "$nfpm" ] || [ "$release" = linux ]; then
        GOBIN="$work" go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2
        nfpm=$work/nfpm
    fi
    # shellcheck disable=SC2086
    for arch in $arches; do
        build linux "$arch"
        (
            cd "$PAYLOAD"
            export TARGET_ARCH="$arch"
            for format do
                config=$root/packaging/nfpm.yaml
                export NOTICE_PATH=/usr/share/doc/welcome/copyright
                if [ "$format" = archlinux ]; then
                    NOTICE_PATH=/usr/share/licenses/welcome/THIRD-PARTY-NOTICES
                    # nFPM 2.49.2 omits the prerelease from .PKGINFO unless
                    # the default epoch (zero) is explicitly specified.
                    case $VERSION in
                        *-*)
                            { cat "$config"; printf '\nepoch: "0"\n'; } > "$work/arch.yaml"
                            config=$work/arch.yaml
                            ;;
                    esac
                fi
                # Only releases override nFPM's native filename, never its metadata.
                target=$root/dist/
                if [ "$release" = linux ]; then
                    target=$target$(package_name "$format" "$arch")
                fi
                "$nfpm" package --config "$config" --packager "$format" --target "$target"
            done
        )
        if [ "$release" = linux ]; then archive; fi
    done
}

case $1 in
    release)
        release=$2
        case $release in
            linux) linux_packages "$linux_arches" deb rpm archlinux ;;
            darwin-*)
                if [ "$release" != "$(go env GOHOSTOS)-$(go env GOHOSTARCH)" ]; then
                    echo "Homebrew bottles require a native $release runner" >&2
                    exit 1
                fi
                build darwin "${release#*-}"
                sh packaging/bottle.sh "$work"
                archive
                ;;
            *)
                build "${release%-*}" "${release##*-}"
                archive
                ;;
        esac
        ;;
    bottle|stage)
        build "$(go env GOHOSTOS)" "$(go env GOHOSTARCH)"
        if [ "$1" = bottle ]; then
            sh packaging/bottle.sh "$work"
        else
            mv "$PAYLOAD/welcome" "$PAYLOAD/THIRD-PARTY-NOTICES" dist/
        fi
        ;;
    linux) linux_packages "amd64 arm64" deb rpm ;;
    deb|rpm|archlinux)
        host=$(go env GOHOSTARCH)
        case $host in
            amd64|arm64) linux_packages "$host" "$1" ;;
            *) echo "Unsupported Linux package architecture: $host" >&2; exit 1 ;;
        esac
        ;;
    *) echo 'Expected release, stage, bottle, linux, deb, rpm, archlinux, verify or verify-linux' >&2; exit 1 ;;
esac
