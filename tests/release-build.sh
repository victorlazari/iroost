#!/bin/sh
# What a release holds (.github/scripts/build-release.sh, formula.sh): one iroost per system and processor, each
# saying the release's version, a checksums.txt that install.sh checks them against, and a Homebrew formula that names
# the same files and checksums. Then the bootstrap installs from that very folder.
R=$(cd "$(dirname "$0")/.." && pwd)
fail=0
say() { echo "FAIL: $*"; fail=1; }
command -v go >/dev/null || { echo "skip: needs go"; exit 0; }
T=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/iroost-rel.XXXXXX")" && pwd -P)
trap 'rm -rf "$T"' EXIT
sum() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

(cd "$R" && sh .github/scripts/build-release.sh 9.9.9 "$T/dist") >"$T/log" 2>&1 || say "build-release.sh failed: $(cat "$T/log")"
for f in iroost-darwin-arm64 iroost-darwin-amd64 iroost-linux-arm64 iroost-linux-amd64; do
  [ -s "$T/dist/$f" ] || { say "no $f in the release"; continue; }
  [ "$(awk -v f="$f" '$2 == f { print $1 }' "$T/dist/checksums.txt")" = "$(sum "$T/dist/$f")" ] || say "checksums.txt is wrong for $f"
done
[ "$(wc -l <"$T/dist/checksums.txt" | tr -d ' ')" = 4 ] || say "checksums.txt does not have one line per file"
[ "$(ls "$T/dist" | wc -l | tr -d ' ')" = 5 ] || say "the release folder holds something else: $(ls "$T/dist")"

case $(uname -s) in Darwin) os=darwin ;; *) os=linux ;; esac
case $(uname -m) in arm64|aarch64) cpu=arm64 ;; *) cpu=amd64 ;; esac
[ "$("$T/dist/iroost-$os-$cpu" version 2>&1)" = "iroost 9.9.9" ] || say "the built iroost does not say the release's version"

# A version that is not X.Y.Z, or no folder: refused before anything is built.
(cd "$R" && sh .github/scripts/build-release.sh v9.9.9 "$T/bad") >/dev/null 2>&1 && say "a version with a v was accepted"
(cd "$R" && sh .github/scripts/build-release.sh 9.9.9) >/dev/null 2>&1 && say "no output folder was accepted"
[ ! -e "$T/bad" ] || say "a refused build left a folder"

# The formula: the version, each file's URL at that tag and its checksum, tmux, and a test that asks the version.
# (PATH without iroost: the script only writes text, and must never run what its text names.)
mkdir -p "$T/trap"; printf '#!/bin/sh\necho ran >>"%s"\n' "$T/ran" >"$T/trap/iroost"; chmod +x "$T/trap/iroost"
PATH="$T/trap:$PATH" sh "$R/.github/scripts/formula.sh" 9.9.9 "$T/dist/checksums.txt" >"$T/iroost.rb" 2>"$T/ferr" || say "formula.sh failed"
[ ! -e "$T/ran" ] && [ ! -s "$T/ferr" ] || say "formula.sh ran iroost, or complained: $(cat "$T/ferr")"
grep -q "Run 'iroost setup'" "$T/iroost.rb" || say "the formula does not say what to run next"
grep -q 'version "9.9.9"' "$T/iroost.rb" || say "the formula does not name the version"
for f in iroost-darwin-arm64 iroost-darwin-amd64 iroost-linux-arm64 iroost-linux-amd64; do
  grep -q "releases/download/v9.9.9/$f\"" "$T/iroost.rb" || say "the formula has no URL for $f"
  grep -q "sha256 \"$(sum "$T/dist/$f")\"" "$T/iroost.rb" || say "the formula has no checksum for $f"
done
grep -q 'depends_on "tmux"' "$T/iroost.rb" || say "the formula does not ask for tmux"
grep -q '=> "iroost"' "$T/iroost.rb" || say "the formula does not install the file as iroost"
if command -v ruby >/dev/null; then ruby -c "$T/iroost.rb" >/dev/null 2>&1 || say "the formula is not valid Ruby"; fi
echo "0000  iroost-linux-amd64" >"$T/short"
sh "$R/.github/scripts/formula.sh" 9.9.9 "$T/short" >/dev/null 2>&1 && say "a formula was written without every checksum"

# The bootstrap, from this release folder, into a temporary home.
mkdir -p "$T/home"
out=$(env -i PATH="$PATH" HOME="$T/home" IROOST_RELEASE_URL="file://$T/dist" /bin/bash "$R/install.sh" --no-setup </dev/null 2>&1) ||
  say "install.sh could not install the release: $out"
[ "$("$T/home/.local/bin/iroost" version 2>&1)" = "iroost 9.9.9" ] || say "install.sh installed something else: $out"

[ $fail = 0 ] && echo ok
exit $fail
