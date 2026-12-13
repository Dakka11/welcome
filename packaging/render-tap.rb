# frozen_string_literal: true

require "json"
require "open3"

def gh(*args)
  output, status = Open3.capture2("gh", *args)
  abort "GitHub CLI failed: #{args.first}" unless status.success?
  output
end

def render_formula(release, sums)
  tag = release.fetch("tag_name")
  abort "Not a stable release: #{tag}" if release.fetch("draft") || release.fetch("prerelease") || !tag.match?(/\Av?\d+(?:\.\d+)*\z/)

  version = tag.delete_prefix("v")
  fields = { "TAG" => tag, "VERSION" => version }
  %w[darwin_arm64 darwin_amd64 linux_arm64 linux_amd64].each do |target|
    name = "welcome_#{version}_#{target}.tar.gz"
    asset = release.fetch("assets").find { |item| item.fetch("name") == name }
    abort "Missing release asset: #{name}" unless asset && asset.fetch("state") == "uploaded"

    digest = asset.fetch("digest").to_s.delete_prefix("sha256:")
    entries = sums.lines(chomp: true).select { |line| line.end_with?("  #{name}") }
    unless digest.match?(/\A[0-9a-f]{64}\z/) && entries == ["#{digest}  #{name}"]
      abort "Missing, duplicate or mismatched SHA-256 for #{name}"
    end
    fields[target] = digest
  end

  template = File.read(File.join(__dir__, "tap.rb.in"))
  template.gsub(/@(\w+)@/) { fields.fetch(Regexp.last_match(1)) }
end

if $PROGRAM_NAME == __FILE__
  repo = "Dakka11/welcome"
  release = JSON.parse(gh("api", "repos/#{repo}/releases/latest"))
  tag = release.fetch("tag_name")
  # A rerun of an older release or a prerelease must not publish a different tag.
  exit if ENV["GITHUB_EVENT_NAME"] == "workflow_run" && ENV.fetch("RELEASE_TAG") != tag

  sums = gh("release", "download", "--repo", repo, "--pattern", "SHA256SUMS", "--output", "-", "--", tag)
  File.write(ARGV.fetch(0), render_formula(release, sums))
  puts tag.delete_prefix("v")
end
