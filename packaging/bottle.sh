#!/bin/sh
set -eu

# brew bottle requires an installed formula. Never replace a user's keg,
# executable, or tap, and keep temporary formula trust out of their profile.
work=$1
: "${VERSION:?}" "${PAYLOAD:?}"
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_INSTALL_CLEANUP=1 HOMEBREW_NO_AUTOREMOVE=1
export XDG_CONFIG_HOME="$work/config"
name=local/welcome/welcome
tap=$(brew --repository local/welcome)
bin=$(brew --prefix)/bin/welcome
if [ -e "$(brew --cellar)/welcome" ] || [ -e "$bin" ] || [ -L "$bin" ]; then
    echo 'Build the bottle on a Homebrew host without welcome installed.' >&2
    exit 1
fi
archive="welcome-$VERSION.tar.gz"
COPYFILE_DISABLE=1 tar -czf "$work/$archive" -C "$PAYLOAD" welcome THIRD-PARTY-NOTICES
sha=$(shasum -a 256 "$work/$archive")
sed -e "s/@VERSION@/$VERSION/g" -e "s/@SHA256@/${sha%% *}/g" packaging/welcome.rb.in > "$work/welcome.rb"

mkdir -p "$(dirname "$tap")"
mkdir "$tap"
installed=false
cleanup() {
    if [ "$installed" = true ]; then brew uninstall --formula "$name"; fi
    rm -f "$tap/welcome.rb" "$tap/$archive"
    rmdir "$tap"
}
trap cleanup EXIT
mv "$work/welcome.rb" "$work/$archive" "$tap/"
brew install --build-bottle "$name"
installed=true
brew test "$name"
(cd dist && brew bottle --no-rebuild "$name")
