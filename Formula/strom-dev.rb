# Strom built from the newest code on main (for the team and testers).
# Released versions come as the cask: brew install --cask hub377/strom/strom
class StromDev < Formula
  desc "File manager for macOS (development build from main)"
  homepage "https://github.com/hub377/Strom"
  license "MIT"
  head "https://github.com/hub377/Strom.git", branch: "main"

  depends_on "go" => :build
  depends_on :macos

  def install
    ENV["STROM_XCODEBUILD"] = "0" # swiftc build: no Xcode project build inside Homebrew's sandbox
    ENV["STROM_NO_DMG"] = "1"     # hdiutil does not run in the sandbox
    ENV["STROM_UPDATES"] = "0"    # no Sparkle: this build is updated with brew upgrade --fetch-HEAD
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

      Get the newest code from main:
        brew upgrade --fetch-HEAD strom-dev
    EOS
  end

  test do
    assert_predicate prefix/"Strom.app/Contents/MacOS/Strom", :executable?
    assert_match(/\d+\.\d+\.\d+/, shell_output("#{bin}/strom --version"))
  end
end
