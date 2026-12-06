#!/bin/sh
# usage: formula.sh <X.Y.Z> <checksums.txt>
# Prints the Homebrew formula of a release: Formula/iroost.rb of the tap (github.com/victorlazari/homebrew-iroost),
# so `brew install victorlazari/iroost/iroost` installs the same files install.sh downloads.
set -eu
version=$1 sums=$2
sha() {
  s=$(awk -v f="iroost-$1" '$2 == f { print $1 }' "$sums")
  [ -n "$s" ] || { echo "formula.sh: no checksum for iroost-$1 in $sums" >&2; exit 1; }
  echo "$s"
}
da=$(sha darwin-arm64)
di=$(sha darwin-amd64)
la=$(sha linux-arm64)
li=$(sha linux-amd64)
base=https://github.com/victorlazari/iroost/releases/download/v$version
cat <<RUBY
class Iroost < Formula
  desc "Your AI coding sessions on every machine, in one clickable list"
  homepage "https://github.com/victorlazari/iroost"
  version "$version"

  depends_on "tmux"

  on_macos do
    on_arm do
      url "$base/iroost-darwin-arm64"
      sha256 "$da"
    end
    on_intel do
      url "$base/iroost-darwin-amd64"
      sha256 "$di"
    end
  end

  on_linux do
    on_arm do
      url "$base/iroost-linux-arm64"
      sha256 "$la"
    end
    on_intel do
      url "$base/iroost-linux-amd64"
      sha256 "$li"
    end
  end

  def install
    bin.install Dir["iroost-*"].first => "iroost"
  end

  def caveats
    "Run 'iroost setup' to finish: it asks a few questions, one at a time."
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/iroost version")
  end
end
RUBY
