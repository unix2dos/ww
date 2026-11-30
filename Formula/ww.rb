class Ww < Formula
  desc "Worktree primitive your AI agents and you share"
  homepage "https://github.com/unix2dos/ww"
  version "0.12.1"

  if OS.mac? && Hardware::CPU.arm?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.1/ww-v0.12.1-darwin-arm64.tar.gz"
    sha256 "8bba2543cd5e0e0db790f7e633fd41cc39053166bfbdd95b74a03fd4e69c1945"
  elsif OS.mac? && Hardware::CPU.intel?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.1/ww-v0.12.1-darwin-amd64.tar.gz"
    sha256 "ac1553bbda1426393f27b114a2c723aac5c8e6abf0adcb2266a11ed5b360322e"
  elsif OS.linux? && Hardware::CPU.arm?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.1/ww-v0.12.1-linux-arm64.tar.gz"
    sha256 "aac244d598786e4086e52bf64b2c48034aaafdf80479a87bddb257d19830d157"
  elsif OS.linux? && Hardware::CPU.intel?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.1/ww-v0.12.1-linux-amd64.tar.gz"
    sha256 "a7b67379c364c0f470b06e052320564d38faa93d4a29eeb5b60bb46071db782c"
  end

  def install
    bin.install "bin/ww-helper"
    libexec.install "shell/ww.sh"
    doc.install "README.md"
  end

  def caveats
    <<~EOS
      `ww` changes the current shell directory, so Homebrew installs the helper and shell library
      but leaves shell activation to you.

      Add one line to your shell rc file:

      For zsh:
        eval "$("#{opt_bin}/ww-helper" init zsh)"

      For bash:
        eval "$("#{opt_bin}/ww-helper" init bash)"
    EOS
  end

  test do
    assert_path_exists libexec/"ww.sh"
    assert_match "Usage: ww-helper", shell_output("#{bin}/ww-helper help")
  end
end
