#!/bin/sh
set -eu

export VERSION="${VERSION-0.1.0}"
case $VERSION in
    ''|*[!0-9.]*) echo 'Expected a numeric VERSION such as 0.1.0' >&2; exit 1 ;;
esac
umask 022
mkdir -p dist
work=$(mktemp -d "${TMPDIR:-/tmp}/welcome.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
export CGO_ENABLED=0 PAYLOAD="$work/payload"
mkdir "$PAYLOAD"

# Ship only the binary and the licenses of the code and fonts it embeds.
# In particular, never package the user's working-directory welcome.json.
build() {
    export GOOS="$1" GOARCH="$2"
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o "$PAYLOAD/welcome" .
    go list -mod=readonly -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . > "$work/modules"
    sort -u "$work/modules" > "$work/deps"
    goroot=$(go env GOROOT)
    # Homebrew stores Go's license at the keg root, above libexec.
    if [ ! -f "$goroot/LICENSE" ]; then goroot=$goroot/..; fi
    {
        printf 'Embedded fonts\n'
        cat fonts/COPYING
        printf '\nGo\n'
        cat "$goroot/LICENSE"
        while read -r name dir; do
            [ -n "$name" ] || continue
            printf '\n%s\n' "$name"
            cat "$dir"/LICENSE*
            if [ -f "$dir/NOTICE" ]; then cat "$dir/NOTICE"; fi
        done < "$work/deps"
    } > "$PAYLOAD/THIRD-PARTY-NOTICES"
}

# The release matrix and the source installer use the same package metadata.
# A source install only needs one host architecture and one package format.
linux_packages() {
    arches=$1
    shift
    root=$PWD
    nfpm=$(command -v nfpm || true)
    if [ -z "$nfpm" ]; then
        GOBIN="$work" go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2
        nfpm=$work/nfpm
    fi
    for arch in $arches; do
        build linux "$arch"
        (
            cd "$PAYLOAD"
            for format do
                TARGET_ARCH="$arch" "$nfpm" package --config "$root/packaging/nfpm.yaml" \
                    --packager "$format" --target "$root/dist/"
            done
        )
    done
}

case $1 in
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
    *) echo 'Expected stage, bottle, linux, deb, rpm, or archlinux' >&2; exit 1 ;;
esac
