#!/bin/sh
# What a person sees typing iroost: bare, it suggests what to do; help lists everything; a typo says where to look.
REPO=$(cd "$(dirname "$0")/.." && pwd)
fail=0
say() { echo "FAIL: $*"; fail=1; }
command -v tmux >/dev/null && command -v go >/dev/null || { echo "skip: needs tmux and go"; exit 0; }
# Go keeps its caches under HOME: they are named before HOME changes, so building iroost downloads nothing again.
GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE); export GOPATH GOCACHE GOMODCACHE
HOME=$(mktemp -d); export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME TMUX TMUX_PANE
# tmux is always this test's own server, whatever -L or -S a command names: `iroost close` ends the layouts' server,
# and on a computer in use that server is a person's.
T_CLI=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/ir.XXXXXX")" && pwd -P)
SOCK_CLI=$T_CLI/tmux.sock
RT=$(command -v tmux)
mkdir -p "$T_CLI/bin"
cat >"$T_CLI/bin/tmux" <<EOF
#!/bin/sh
n=\$# skip= opts=1
while [ \$n -gt 0 ]; do
  x=\$1; shift; n=\$((n - 1))
  if [ -n "\$skip" ]; then skip=
  elif [ -n "\$opts" ] && { [ "\$x" = -L ] || [ "\$x" = -S ]; }; then skip=1
  else case \$x in -*) ;; *) opts= ;; esac; set -- "\$@" "\$x"; fi
done
exec "$RT" -S "$SOCK_CLI" "\$@"
EOF
chmod +x "$T_CLI/bin/tmux"
PATH=$T_CLI/bin:$PATH; export PATH
# The tool under test is the Go binary: IROOST_BIN names one already built, else it is built here.
P=${IROOST_BIN:-$T_CLI/iroost}
[ -n "$IROOST_BIN" ] || (cd "$REPO" && go build -o "$P" ./cmd/iroost) || { echo "FAIL: go build ./cmd/iroost"; exit 1; }

# iroost (no arguments): a short list of suggestions that names `iroost open`, exit 0.
out=$("$P" 2>&1); rc=$?
[ "$rc" = 0 ] || say "bare iroost: want rc 0 got $rc"
echo "$out" | grep -q 'iroost open' || say "bare iroost does not suggest 'iroost open'"
echo "$out" | grep -q 'iroost help' || say "bare iroost does not point to 'iroost help'"
[ "$(echo "$out" | wc -l)" -le 16 ] || say "bare iroost is a wall of text ($(echo "$out" | wc -l) lines), want <= 16"

# iroost help: every command, including the ones the suggestions leave out.
out=$("$P" help 2>&1); rc=$?
[ "$rc" = 0 ] || say "iroost help: want rc 0 got $rc"
echo "$out" | grep -q 'iroost remote on' || say "iroost help does not list 'remote on'"
echo "$out" | grep -q 'iroost splash' || say "iroost help does not list 'splash'"
echo "$out" | grep -q 'iroost close' || say "iroost help does not list 'close'"
[ "$("$P" --help 2>&1)" = "$out" ] || say "--help differs from help"

# iroost close with nothing open: says so, rc 0, and the machines' tmux sessions stay (it never touches them).
out=$("$P" close 2>&1); rc=$?
[ "$rc" = 0 ] || say "close: want rc 0 got $rc"
echo "$out" | grep -qi 'keep running' || say "close does not say the tmux sessions keep running: $out"

# iroost close ends a running panel/viewer process (here a stand-in with the same command line), not a bystander.
# (bash names the stand-in with exec -a; a plain sh may not know how.)
if command -v bash >/dev/null; then
bash -c 'exec -a "$1" sleep 60' bash "$P _viewer 4242" & v=$!
sleep 30 & b=$!
"$P" close >/dev/null 2>&1; sleep 0.5
kill -0 $v 2>/dev/null && say "close left a viewer running" && kill $v
kill -0 $b 2>/dev/null || say "close killed a bystander"
kill $b 2>/dev/null
fi

# iroost profile add (local): all three lookups in one go, the file written; remove takes it away.
mkdir -p "$HOME/r"
"$P" profile add t1 --local --repos "$HOME/r" --claude /bin/sh >/dev/null 2>&1
grep -q '^claude=/bin/sh' "$HOME/.config/iroost/profiles/t1.conf" || say "profile add did not write the profile"
"$P" profile remove t1 >/dev/null 2>&1; [ ! -e "$HOME/.config/iroost/profiles/t1.conf" ] || say "profile remove left the file"

# iroost start (local): a new terminal session really starts, and its tmux title is the session name.
# (A stray ' inside the single-quoted script sent to the machine once broke every new session.)
"$P" profile add t2 --local --repos "$HOME/r" --claude /bin/sh >/dev/null 2>&1
out=$(IROOST_DIR="$HOME/r" "$P" start t2 term clitest 2>&1); rc=$?
[ "$rc" = 0 ] || say "start: want rc 0 got $rc: $out"
echo "$out" | grep -q '^started' || say "start did not say 'started': $out"
[ "$("$RT" -S "$SOCK_CLI" show-options -v -t '=clitest:' set-titles-string 2>/dev/null)" = '#{session_name}' ] || say "start did not set the terminal title to the session name"
"$RT" -S "$SOCK_CLI" kill-server 2>/dev/null
"$P" profile remove t2 >/dev/null 2>&1

# fzf is gone: nothing iroost sends to a machine names it.
grep -il 'fzf' "$REPO"/scripts/* 2>/dev/null | while read -r f; do echo "FAIL: $f still names fzf"; done | grep . && fail=1

# list and prs print through the same program as the panel: no second binary to build or to find.
out=$("$P" list 2>&1); rc=$?
[ "$rc" = 0 ] || say "list: want rc 0 got $rc: $out"

# Opening a panel sweeps what earlier panels left more than a day ago (_sweep), and only that: the Pokémon picked by
# hand per session, the downloaded art, the remote's files, the alert state and the keyboard lock are kept however old.
C=$HOME/.cache/iroost
mkdir -p "$C/pokemon/local" "$C/pokemon-art/0025" "$C/remote" "$C/seen/local"
: >"$C/keylock"; : >"$C/seen/local/work"; touch -t 202001010000 "$C/keylock" "$C/seen/local/work" "$C/seen/local" "$C/seen"
echo 25 >"$C/pokemon/local/work"; : >"$C/pokemon-art/0025/term.png"; : >"$C/remote/session"; : >"$C/41.cache"; : >"$C/42.cache"
touch -t 202001010000 "$C/pokemon/local/work" "$C/pokemon/local" "$C/pokemon" "$C/pokemon-art/0025/term.png" \
  "$C/pokemon-art/0025" "$C/pokemon-art" "$C/remote/session" "$C/remote" "$C/41.cache"
# Panel 43 has been open for years (a stand-in with a panel's command line): its files are in use, whatever their age.
: >"$C/43.mode"; touch -t 202001010000 "$C/43.mode"
sh -c 'sleep 20; :' "$P" _panel 43 & live=$!
"$P" _sweep >/dev/null 2>&1
kill $live 2>/dev/null; wait $live 2>/dev/null
[ -e "$C/43.mode" ] || say "_sweep deleted the files of a panel that is still open"

# _goto (a click on a notification) asks an open panel to come forward, and says 2 when none is. No session is named,
# so no viewer is touched; a tmux layout with no terminal recorded, so no app is brought forward.
printf tmux >"$C/43.mode"
sh -c 'sleep 20; :' "$P" _panel 43 & live=$!
"$P" _goto >/dev/null 2>&1; rc=$?
[ "$rc" = 0 ] && [ -e "$C/43.goto" ] || say "_goto with a panel open: want rc 0 and 43.goto, got $rc"
kill $live 2>/dev/null; wait $live 2>/dev/null
rm -f "$C/43.goto"
"$P" _goto >/dev/null 2>&1; rc=$?
[ "$rc" = 2 ] && [ ! -e "$C/43.goto" ] || say "_goto with no panel open: want rc 2 and nothing written, got $rc"
[ "$(cat "$C/pokemon/local/work" 2>/dev/null)" = 25 ] || say "_sweep deleted the Pokémon picked for a session"
[ -e "$C/pokemon-art/0025/term.png" ] || say "_sweep deleted the downloaded Pokémon art"
[ -e "$C/remote/session" ] || say "_sweep deleted the remote's files"
[ -e "$C/seen/local/work" ] && [ -e "$C/keylock" ] || say "_sweep deleted the alert state or the keyboard lock"
[ ! -e "$C/41.cache" ] || say "_sweep kept a panel's file from years ago"
[ -e "$C/42.cache" ] || say "_sweep deleted a panel's file from today"

# iroost nonsense: nothing on stdout, a pointer on stderr, rc 1.
out=$("$P" nonsense 2>/dev/null); rc=$?
[ "$rc" = 1 ] || say "unknown command: want rc 1 got $rc"
[ -z "$out" ] || say "unknown command wrote to stdout: $out"
"$P" nonsense 2>&1 >/dev/null | grep -q "iroost help" || say "unknown command does not point to 'iroost help'"

# The old name is gone from everything it prints.
for a in "" help version doctor; do
  "$P" $a 2>&1 | grep -qi 'lzr1' && say "'iroost $a' still prints the old name"
done

# iroost version: "iroost X.Y.Z".
# iroost version: the release it was built from (the tag, set by the release build), never a constant in the source.
"$P" version | grep -Eq '^iroost (dev|[0-9]+\.[0-9]+\.[0-9]+)$' || say "version: want 'iroost X.Y.Z' (or dev, built by hand)"
V=$T_CLI/iroost-v; (cd "$REPO" && go build -ldflags '-X main.version=9.8.7' -o "$V" ./cmd/iroost) && [ "$("$V" version)" = "iroost 9.8.7" ] ||
  say "version does not come from the release build's -X main.version"

"$RT" -S "$SOCK_CLI" kill-server 2>/dev/null
rm -rf "$HOME" "$T_CLI"
[ $fail = 0 ] && echo ok
exit $fail
