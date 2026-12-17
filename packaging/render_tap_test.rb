# frozen_string_literal: true

require "minitest/autorun"
require_relative "render-tap"

class RenderTapTest < Minitest::Test
  TARGETS = %w[darwin_arm64 darwin_amd64 linux_arm64 linux_amd64].freeze

  def build_fixture(version: "0.2.0", tag: "v0.2.0", draft: false, prerelease: false, state: "uploaded")
    digests = TARGETS.each_with_index.to_h { |t, i| [t, format("%064x", i + 1)] }
    assets = TARGETS.map do |target|
      {
        "name" => "welcome_#{version}_#{target}.tar.gz",
        "state" => state,
        "digest" => "sha256:#{digests.fetch(target)}"
      }
    end
    sums = TARGETS.map { |t| "#{digests.fetch(t)}  welcome_#{version}_#{t}.tar.gz" }.join("\n") + "\n"
    release = { "tag_name" => tag, "draft" => draft, "prerelease" => prerelease, "assets" => assets }
    [release, sums, digests]
  end

  def test_renders_valid_formula
    release, sums, digests = build_fixture
    formula = render_formula(release, sums)

    assert_includes formula, 'license "MIT"'
    assert_includes formula, 'version "0.2.0"'
    assert_includes formula, "def caveats"
    assert_includes formula, 'welcome --version'
    TARGETS.each do |target|
      assert_includes formula, "welcome_0.2.0_#{target}.tar.gz"
      assert_includes formula, %(sha256 "#{digests.fetch(target)}")
    end
    refute_match(/@\w+@/, formula)
  end

  def test_rejects_draft_or_prerelease_or_bad_tag
    [
      build_fixture(draft: true),
      build_fixture(prerelease: true),
      build_fixture(tag: "v0.2.0-rc.1", version: "0.2.0-rc.1")
    ].each do |release, sums, _|
      assert_raises(SystemExit) { capture_io { render_formula(release, sums) } }
    end
  end

  def test_rejects_missing_or_mismatched_assets
    release, sums, _ = build_fixture(state: "starter")
    assert_raises(SystemExit) { capture_io { render_formula(release, sums) } }

    release, sums, _ = build_fixture
    release["assets"].pop
    assert_raises(SystemExit) { capture_io { render_formula(release, sums) } }

    release, sums, _ = build_fixture
    bad_sums = sums.sub("0000000000000000000000000000000000000000000000000000000000000001", "f" * 64)
    assert_raises(SystemExit) { capture_io { render_formula(release, bad_sums) } }

    release, sums, _ = build_fixture
    dup_sums = sums + sums.lines.first
    assert_raises(SystemExit) { capture_io { render_formula(release, dup_sums) } }
  end
end
