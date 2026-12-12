#!/bin/sh
set -eu

case ${VERSION:-} in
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

case $1 in
    bottle)
        build "$(go env GOHOSTOS)" "$(go env GOHOSTARCH)"
        sh packaging/bottle.sh "$work"
        ;;
    linux)
        # Build-time tool only; keep its module graph out of welcome's go.mod.
        GOBIN="$work" go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2
        root=$PWD
        for arch in amd64 arm64; do
            build linux "$arch"
            (
                cd "$PAYLOAD"
                for format in deb rpm; do
                    TARGET_ARCH="$arch" "$work/nfpm" package --config "$root/packaging/nfpm.yaml" \
                        --packager "$format" --target "$root/dist/"
                done
            )
        done
        ;;
    *) echo 'Expected bottle or linux' >&2; exit 1 ;;
esac
