# Strom built on your Mac from source: the latest release (brew install
# hub377/strom/strom-dev), or the newest code on main (add --HEAD).
# Signed, ready-built releases will come as the cask: brew install --cask hub377/strom/strom
class StromDev < Formula
  desc "File manager for macOS (built from source)"
  homepage "https://github.com/hub377/Strom"
  url "https://github.com/hub377/Strom.git",
      tag:      "v1.3.0",
      revision: "1e171e248ed3b5d5899e320a3cc8ff36aa055222"
  license "MIT"
  head "https://github.com/hub377/Strom.git", branch: "main"

  livecheck do
    url :stable
    strategy :github_latest
  end

  depends_on "go" => :build
  depends_on :macos

  def install
    ENV["STROM_XCODEBUILD"] = "0" # swiftc build: no Xcode project build inside Homebrew's sandbox
    ENV["STROM_NO_DMG"] = "1"     # hdiutil does not run in the sandbox
    ENV["STROM_UPDATES"] = "0"    # no Sparkle: this build is updated with brew upgrade
    system "bash", "scripts/build-mac.sh"
    prefix.install "dist/Strom.app"
    bin.install_symlink prefix/"Strom.app/Contents/MacOS/strom-cli" => "strom"
  end

  def caveats
    <<~EOS
      Put Strom into your Applications folder (Spotlight, Launchpad, Dock):
        ln -sfn #{opt_prefix}/Strom.app /Applications/Strom.app
      If /Applications/Strom.app is a copy (from build-strom.sh or the DMG),
      move it to the Trash first.

      Update to the next release:
        brew update && brew upgrade strom-dev
      Or follow the newest code on main instead:
        brew reinstall --HEAD strom-dev   (later: brew upgrade --fetch-HEAD strom-dev)
    EOS
  end

  test do
    assert_predicate prefix/"Strom.app/Contents/MacOS/Strom", :executable?
    assert_match(/\d+\.\d+\.\d+/, shell_output("#{bin}/strom --version"))
  end
end
