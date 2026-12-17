class Welcome < Formula
  desc "Configurable terminal greeting with native system and network statistics"
  homepage "https://github.com/Dakka11/welcome"
  license "MIT"
  head "https://github.com/Dakka11/welcome.git", branch: "main"

  depends_on "go" => :build

  def install
    ENV["VERSION"] = "dev"
    system "sh", "packaging/package.sh", "stage"
    bin.install "dist/welcome"
    pkgshare.install "dist/THIRD-PARTY-NOTICES"
  end

  test do
    assert_match "welcome dev", shell_output("#{bin}/welcome --version")
    ENV["WELCOME_OFFLINE"] = "1"
    ENV["COLUMNS"] = "100"
    output = shell_output(bin/"welcome")
    assert_match "Welcome back,", output
    assert_match "Ready when you are.", output
    refute_match "IPv4:", output
  end
end
