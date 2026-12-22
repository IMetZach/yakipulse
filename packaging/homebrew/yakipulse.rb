# Copyright (c) 2026 Zach
# SPDX-License-Identifier: MIT

class Yakipulse < Formula
  desc "Terminal ROM sorter and auditor"
  homepage "https://github.com/IMetZach/yakipulse"
  license "MIT"
  head "https://github.com/IMetZach/yakipulse.git", branch: "main"

  depends_on "go" => :build
  depends_on macos: :ventura

  def install
    ENV["CGO_ENABLED"] = "0"
    ENV["GOTOOLCHAIN"] = "local"
    version_s = (buildpath/"VERSION").read.strip.sub(/\Av/, "")
    commit = Utils.safe_popen_read("git", "rev-parse", "--short=12", "HEAD").strip
    date = Time.now.utc.strftime("%Y-%m-%d")
    ldflags = %W[
      -s -w
      -X github.com/IMetZach/yakipulse/internal/version.stamped=#{version_s}
      -X github.com/IMetZach/yakipulse/internal/version.commit=#{commit}
      -X github.com/IMetZach/yakipulse/internal/version.date=#{date}
    ]
    system "go", "build", "-trimpath", "-ldflags", ldflags.join(" "), "-o", "yakipulse", "./cmd/yakipulse"
    bin.install "yakipulse"
    man1.install "docs/yakipulse.1"
    (buildpath/"yakipulse.bash").write Utils.safe_popen_read("#{bin}/yakipulse", "completion", "bash")
    (buildpath/"_yakipulse").write Utils.safe_popen_read("#{bin}/yakipulse", "completion", "zsh")
    (buildpath/"yakipulse.fish").write Utils.safe_popen_read("#{bin}/yakipulse", "completion", "fish")
    bash_completion.install "yakipulse.bash" => "yakipulse"
    zsh_completion.install "_yakipulse"
    fish_completion.install "yakipulse.fish"
  end

  test do
    output = shell_output("#{bin}/yakipulse --version")
    assert_match "YakiPulse", output
    assert_match "MIT", output
    assert_match "https://github.com/IMetZach/yakipulse", output
  end
end
