#!/usr/bin/env bash
# iroost bootstrap, for macOS and Linux (bash 3.2 and later). It puts one program, iroost, in ~/.local/bin and
# starts `iroost setup`, which asks before it installs or changes anything else.
#
#   curl -fsSL https://raw.githubusercontent.com/victorlazari/iroost/main/install.sh | bash
#   ./install.sh                 download the latest release for this computer and check it against its checksum
#   ./install.sh --from-source   build this checkout instead (needs Go); downloads nothing
#   ./install.sh --no-setup      install only; run `iroost setup` yourself later
#
# To remove it: `iroost setup --undo` (the lines it added to your shell's startup file), then delete
# ~/.local/bin/iroost. Your profiles stay in ~/.config/iroost.
set -eu
BASE=${IROOST_RELEASE_URL:-https://github.com/victorlazari/iroost/releases/latest/download}
BIN=$HOME/.local/bin SRC=0 SETUP=1 tmp=
die() { echo "iroost: $*" >&2; exit 1; }
for a in "$@"; do
  case $a in
    --from-source) SRC=1 ;;
    --no-setup) SETUP=0 ;;
    -h|--help) sed -n '2,/^set -eu/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) die "unknown option: $a (see ./install.sh --help)" ;;
  esac
done
mkdir -p "$BIN"
tmp=$(mktemp "$BIN/.iroost.XXXXXX"); trap 'rm -f "$tmp" "$tmp.sums"' EXIT
if [ $SRC = 1 ]; then
  command -v go >/dev/null || die "--from-source needs Go: https://go.dev/dl (or leave the option out to download iroost)"
  here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
  v=$(git -C "$here" describe --tags --always --dirty 2>/dev/null || echo source)
  (cd "$here" && go build -trimpath -ldflags "-X main.version=${v#v}" -o "$tmp" ./cmd/iroost) || die "the build failed (above)"
else
  case $(uname -s) in Darwin) os=darwin ;; Linux) os=linux ;; *) die "iroost runs on macOS and Linux, not on $(uname -s)" ;; esac
  case $(uname -m) in arm64|aarch64) cpu=arm64 ;; x86_64|amd64) cpu=amd64 ;; *) die "there is no iroost for this processor ($(uname -m))" ;; esac
  f=iroost-$os-$cpu
  curl -fsSL -o "$tmp" "$BASE/$f" || die "could not download $BASE/$f"
  curl -fsSL -o "$tmp.sums" "$BASE/checksums.txt" || die "could not download $BASE/checksums.txt"
  want=$(awk -v f="$f" '$2 == f { print $1 }' "$tmp.sums")
  if command -v sha256sum >/dev/null; then got=$(sha256sum "$tmp"); else got=$(shasum -a 256 "$tmp"); fi
  rm -f "$tmp.sums"
  [ -n "$want" ] && [ "$want" = "${got%% *}" ] || die "$f does not match its checksum: nothing was installed"
fi
chmod 755 "$tmp"
mv -f "$tmp" "$BIN/iroost"  # replaces an older install's link into a clone; never writes through it
echo "$("$BIN/iroost" version) is installed: $BIN/iroost"
case ":$PATH:" in *":$BIN:"*) ;; *) echo "$BIN is not on your PATH yet: iroost setup offers to add it" ;; esac
[ $SETUP = 1 ] || exit 0
if [ -t 0 ]; then exec "$BIN/iroost" setup; fi
# Piped in (curl ... | bash): the questions need the keyboard, not the pipe.
if (exec </dev/tty) 2>/dev/null; then exec "$BIN/iroost" setup </dev/tty; fi
exec "$BIN/iroost" setup --plain
