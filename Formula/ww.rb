class Ww < Formula
  desc "Worktree primitive your AI agents and you share"
  homepage "https://github.com/unix2dos/ww"
  version "0.12.0"

  if OS.mac? && Hardware::CPU.arm?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.0/ww-v0.12.0-darwin-arm64.tar.gz"
    sha256 "c872ab93280f5ff52ab7e429d051984d080450163fe5f842bba5f6845adecb0d"
  elsif OS.mac? && Hardware::CPU.intel?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.0/ww-v0.12.0-darwin-amd64.tar.gz"
    sha256 "0f494cf6ac718920a9296308bac538cf5bc8a7475fde44301b378a596bb74318"
  elsif OS.linux? && Hardware::CPU.arm?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.0/ww-v0.12.0-linux-arm64.tar.gz"
    sha256 "7499cbad88469619e63370651c72136b1386d2c5f6bdf9b3161899c37a90509e"
  elsif OS.linux? && Hardware::CPU.intel?
    url "https://github.com/unix2dos/ww/releases/download/v0.12.0/ww-v0.12.0-linux-amd64.tar.gz"
    sha256 "da73ca866cd77b4b02ce744fa38d9ebe0dd566d78d49240838ab9b5f9d4818c4"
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
