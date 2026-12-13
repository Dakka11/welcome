package packaging

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Model a downloaded release, independently of the build script's target list.
func releaseDir(t *testing.T, version, rpmVersion, archVersion string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("asset"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range strings.Fields(`darwin_amd64 darwin_arm64 linux_amd64 linux_arm64
		freebsd_amd64 openbsd_amd64 netbsd_amd64 dragonfly_amd64 solaris_amd64 illumos_amd64 aix_ppc64`) {
		write("welcome_" + version + "_" + target + ".tar.gz")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		write("welcome_" + version + "-1_" + arch + ".deb")
	}
	for _, arch := range []string{"x86_64", "aarch64"} {
		write("welcome-" + rpmVersion + "-1." + arch + ".rpm")
		write("welcome-" + archVersion + "-1-" + arch + ".pkg.tar.zst")
	}
	write("welcome--" + version + ".sequoia.bottle.tar.gz")
	write("welcome--" + version + ".arm64_sequoia.bottle.tar.gz")
	return dir
}

func verify(t *testing.T, version, dir string, wantError bool) {
	t.Helper()
	cmd := exec.Command("sh", "packaging/package.sh", "verify", dir)
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "VERSION="+version)
	if out, err := cmd.CombinedOutput(); (err != nil) != wantError {
		t.Fatalf("verify %s: %v, want error %t\n%s", version, err, wantError, out)
	}
}

func TestReleaseAssets(t *testing.T) {
	for _, tc := range []struct{ version, rpm, arch string }{
		{"1.2.3", "1.2.3", "1.2.3"},
		{"1.2.3-rc.1", "1.2.3-rc.1", "1.2.3rc.1"},
		{"1.2.3-rc-1", "1.2.3-rc_1", "1.2.3rc_1"},
	} {
		verify(t, tc.version, releaseDir(t, tc.version, tc.rpm, tc.arch), false)
	}
}

func TestInvalidReleaseAssets(t *testing.T) {
	const version = "1.2.3-rc.1"
	for _, tc := range []struct{ name, from, to string }{
		{"native name", "welcome_1.2.3-rc.1-1_amd64.deb", "welcome_1.2.3~rc.1-1_amd64.deb"},
		{"swapped target", "welcome_1.2.3-rc.1_freebsd_amd64.tar.gz", "welcome_1.2.3-rc.1_freebsd_arm64.tar.gz"},
		{"stale version", "welcome-1.2.3-rc.1-1.aarch64.rpm", "welcome-1.2.2-1.aarch64.rpm"},
		{"duplicate architecture", "welcome--1.2.3-rc.1.sequoia.bottle.tar.gz", "welcome--1.2.3-rc.1.arm64_tahoe.bottle.tar.gz"},
		{"missing", "welcome-1.2.3rc.1-1-x86_64.pkg.tar.zst", ""},
		{"extra", "", "welcome_1.2.3-rc.1_linux_riscv64.tar.gz"},
		{"empty", "welcome--1.2.3-rc.1.arm64_sequoia.bottle.tar.gz", "welcome--1.2.3-rc.1.arm64_sequoia.bottle.tar.gz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := releaseDir(t, version, version, "1.2.3rc.1")
			from, to := filepath.Join(dir, tc.from), filepath.Join(dir, tc.to)
			var err error
			switch {
			case tc.from == "":
				err = os.WriteFile(to, []byte("extra"), 0600)
			case tc.to == "":
				err = os.Remove(from)
			case tc.from == tc.to:
				err = os.Truncate(from, 0)
			default:
				err = os.Rename(from, to)
			}
			if err != nil {
				t.Fatal(err)
			}
			verify(t, version, dir, true)
		})
	}
}
