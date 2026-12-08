#!/bin/bash
# install.sh, the bootstrap: it downloads the release binary for this computer from a release server (here a
# stand-in on 127.0.0.1), checks it against the release's checksums, puts it in ~/.local/bin and runs `iroost setup`.
# Everything happens in a temporary HOME; nothing of the person's is read or changed.
R=$(cd "$(dirname "$0")/.." && pwd)
fail=0
say() { echo "FAIL: $*"; fail=1; }
T=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/iroost-boot.XXXXXX")" && pwd -P)
GOENV=; command -v go >/dev/null && GOENV="GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE)"
trap '[ -n "${srv:-}" ] && kill "$srv" 2>/dev/null; rm -rf "$T"' EXIT

/bin/bash -n "$R/install.sh" || say "install.sh is not valid for this bash ($BASH_VERSION)"
n=$(grep -cvE '^[[:space:]]*(#|$)' "$R/install.sh"); [ "$n" -le 42 ] || say "install.sh has $n lines of code: a bootstrap is about 40"
grep -nE '\[\[|\(\(|declare -A|mapfile|readarray|\$\{[A-Za-z_]+\^\^?\}|\$\{[A-Za-z_]+,,?\}|&>>|\|&' "$R/install.sh" | grep -v '^[0-9]*:#' &&
  say "install.sh uses syntax bash 3.2 or plain sh users would trip on (above)"

case $(uname -s) in Darwin) os=darwin ;; *) os=linux ;; esac
case $(uname -m) in arm64|aarch64) cpu=arm64 ;; *) cpu=amd64 ;; esac
asset=iroost-$os-$cpu
sum() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

# The release: a stand-in iroost that says its version and records being asked to set up.
mkdir -p "$T/rel"
printf '#!/bin/sh\ncase $1 in version) echo "iroost 9.9.9" ;; *) echo "$*" >>"$HOME/ran" ;; esac\n' >"$T/rel/$asset"
printf '%s  %s\n%s  %s\n' "$(sum "$T/rel/$asset")" "$asset" 0000 iroost-other-cpu >"$T/rel/checksums.txt"
python3 -c '
import http.server, functools, sys
h = functools.partial(http.server.SimpleHTTPRequestHandler, directory=sys.argv[1])
s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), h)
print(s.server_address[1], flush=True); s.serve_forever()' "$T/rel" >"$T/port" 2>/dev/null & srv=$!
i=0; while [ ! -s "$T/port" ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
URL=http://127.0.0.1:$(cat "$T/port")

# boot HOME ARGS...: install.sh in that home, with no terminal on stdin
boot() { h=$1; shift; mkdir -p "$h"; env -i PATH="$PATH" HOME="$h" $GOENV IROOST_RELEASE_URL="$URL" /bin/bash "$R/install.sh" "$@" </dev/null 2>&1; }

# 1. A first install: the binary, executable, and the setup started.
out=$(boot "$T/h1"); rc=$?
[ $rc = 0 ] || say "first install: rc $rc: $out"
[ -x "$T/h1/.local/bin/iroost" ] && [ ! -L "$T/h1/.local/bin/iroost" ] || say "no iroost program in ~/.local/bin: $out"
[ "$("$T/h1/.local/bin/iroost" version 2>/dev/null)" = "iroost 9.9.9" ] || say "the installed program is not the release's"
echo "$out" | grep -q '9\.9\.9' || say "the bootstrap does not say which version it installed: $out"
# (With no keyboard to ask on, as here, it starts the line-by-line setup.)
grep -qxE 'setup( --plain)?' "$T/h1/ran" 2>/dev/null || say "iroost setup was not started"
ls -A "$T/h1/.local/bin" | grep -vx iroost | grep . && say "the bootstrap left other files in ~/.local/bin"

# 2. --no-setup installs and asks nothing.
out=$(boot "$T/h2" --no-setup); rc=$?
[ $rc = 0 ] && [ -x "$T/h2/.local/bin/iroost" ] && [ ! -e "$T/h2/ran" ] || say "--no-setup: rc $rc, or setup ran: $out"

# 3. A download that does not match its checksum installs nothing, and an install already there stays.
cp "$T/rel/$asset" "$T/good"; echo '# tampered' >>"$T/rel/$asset"
out=$(boot "$T/h3"); rc=$?
[ $rc != 0 ] && [ ! -e "$T/h3/.local/bin/iroost" ] && [ ! -e "$T/h3/ran" ] || say "a tampered download was installed or run: $out"
echo "$out" | grep -qi 'checksum' || say "a tampered download is not explained: $out"
ls -A "$T/h3/.local/bin" 2>/dev/null | grep . && say "a refused download left files in ~/.local/bin"
out=$(boot "$T/h1" --no-setup); [ "$("$T/h1/.local/bin/iroost" version)" = "iroost 9.9.9" ] || say "a refused download replaced a working install"
cp "$T/good" "$T/rel/$asset"

# 4. A release with no checksum line for this file installs nothing.
cp "$T/rel/checksums.txt" "$T/sums"; echo "0000  iroost-other-cpu" >"$T/rel/checksums.txt"
out=$(boot "$T/h4"); rc=$?
[ $rc != 0 ] && [ ! -e "$T/h4/.local/bin/iroost" ] || say "installed without a checksum to check against: $out"
cp "$T/sums" "$T/rel/checksums.txt"

# 5. No such file on the server (a CPU with no build): said, nothing installed.
mv "$T/rel/$asset" "$T/rel/away"
out=$(boot "$T/h5"); rc=$?
[ $rc != 0 ] && [ ! -e "$T/h5/.local/bin/iroost" ] && echo "$out" | grep -q "$asset" || say "a missing download is not explained: rc $rc: $out"
mv "$T/rel/away" "$T/rel/$asset"

# 6. An older install is a link into a clone (~/.local/bin/iroost -> clone/bin/iroost): the link is replaced by the
#    program, and the clone's file is not written through it.
mkdir -p "$T/h6/.local/bin" "$T/clone/bin"; echo old-zsh-tool >"$T/clone/bin/iroost"
ln -s "$T/clone/bin/iroost" "$T/h6/.local/bin/iroost"
out=$(boot "$T/h6" --no-setup); rc=$?
[ $rc = 0 ] && [ ! -L "$T/h6/.local/bin/iroost" ] && [ -x "$T/h6/.local/bin/iroost" ] || say "the old link was not replaced: $out"
[ "$(cat "$T/clone/bin/iroost")" = old-zsh-tool ] || say "the bootstrap wrote through the old link into the clone"

# 7. A computer iroost has no build for says so.
mkdir -p "$T/fake"; printf '#!/bin/sh\n[ "$1" = -s ] && echo Plan9 || echo vax\n' >"$T/fake/uname"; chmod +x "$T/fake/uname"
out=$(PATH="$T/fake:$PATH" boot "$T/h7"); rc=$?
[ $rc != 0 ] && echo "$out" | grep -q 'Plan9' && [ ! -e "$T/h7/.local/bin/iroost" ] || say "an unsupported system is not explained: $out"

# 8. An option it does not know stops before anything is downloaded.
out=$(boot "$T/h8" --yes); rc=$?
[ $rc != 0 ] && [ ! -e "$T/h8/.local/bin" ] && echo "$out" | grep -q -- '--yes' || say "an unknown option was not refused: $out"

# 9. --from-source builds this checkout (needs Go), with the checkout's version, and downloads nothing.
if command -v go >/dev/null; then
  out=$(IROOST_RELEASE_URL=http://127.0.0.1:1 boot "$T/h9" --from-source --no-setup); rc=$?
  [ $rc = 0 ] && [ -x "$T/h9/.local/bin/iroost" ] || say "--from-source: rc $rc: $out"
  v=$("$T/h9/.local/bin/iroost" version 2>&1)
  case $v in "iroost "?*) ;; *) say "the built iroost does not say its version: $v" ;; esac
  [ "$v" != "iroost dev" ] || say "--from-source did not stamp the checkout's version"
else echo "skip: --from-source needs go"; fi

[ $fail = 0 ] && echo ok
exit $fail
