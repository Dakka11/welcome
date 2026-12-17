#!/bin/sh
# Run from the checkout with a fresh destination and a dedicated signing keyring.
set -eu
: "${VERSION:?Set the stable package version}"
# shellcheck source=packaging/release.sh
. ./packaging/release.sh
packages=$(realpath "$1")
site=$2
key=$(gpg --batch --with-colons --show-keys packaging/welcome.asc | awk -F: '$1 == "fpr" {print $10; exit}')
test -n "$key"
gpg --batch --list-secret-keys "$key" >/dev/null

mkdir "$site"
cp packaging/welcome.asc "$site/"
printf '%s\n' "$VERSION" > "$site/version.txt"
# shellcheck disable=SC2086
for arch in $linux_arches; do
    native=$(native_arch "$arch")
    deb=$(package_name deb "$arch")
    rpm=$(package_name rpm "$arch")
    pkg=$(package_name archlinux "$arch")
    mkdir -p "$site/apt/$arch" "$site/rpm/$native" "$site/arch/$native"
    (
        cd "$site/apt/$arch"
        cp "$packages/$deb" .
        apt-ftparchive packages . > Packages
        gzip -n -c Packages > Packages.gz
        apt-ftparchive -o APT::FTPArchive::Release::Origin=Dakka11 release . > Release
        gpg --batch -u "$key" --clearsign -o InRelease Release
    )
    (
        cd "$site/rpm/$native"
        # Signing changes the RPM bytes. Never modify the checksummed release.
        cp "$packages/$rpm" .
        rpmsign --define "__gpg /usr/bin/gpg" --define "_gpg_name $key" \
            --define '_gpg_digest_algo sha256' --addsign "$rpm"
        createrepo_c .
        gpg --batch -u "$key" --armor --detach-sign repodata/repomd.xml
    )
    (
        cd "$site/arch/$native"
        cp "$packages/$pkg" .
        gpg --batch -u "$key" --detach-sign "$pkg"
        # repo-add embeds the package signature and signs the database. The
        # Pages uploader dereferences the .db and .db.sig symlinks it creates.
        repo-add --sign --key "$key" dakka11-welcome.db.tar.gz "$pkg"
    )
done
