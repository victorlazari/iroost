#!/bin/sh
# What a listing concludes from the session scan (scripts/list.sh, through `iroost list`) on a real tmux server of its
# own:
# - the server cannot be reached (its socket refuses this user): the profile is down and its last rows stay (stale);
#   nothing reads as "no sessions";
# - the server is gone (no server running, or no socket at all): a fresh, positively empty answer, so the profile is
#   online with no rows.
# What the panel then does with the sessions' alert state is internal/alert's tests.
REPO=$(cd "$(dirname "$0")/.." && pwd)
fail=0
say() { echo "FAIL: $*"; fail=1; }
command -v tmux >/dev/null && command -v go >/dev/null || { echo "skip: needs tmux and go"; exit 0; }
[ "$(id -u)" = 0 ] && { echo "skip: root ignores the socket's permissions"; exit 0; }
# Go keeps its caches under HOME: they are named before HOME changes, so building iroost downloads nothing again.
if command -v go >/dev/null; then
  GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE); export GOPATH GOCACHE GOMODCACHE
fi
T=$(cd "$(mktemp -d)" && pwd -P); HOME=$T/home; export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME TMUX TMUX_PANE
mkdir -p "$HOME" "$T/bin" "$T/sock" "$T/w"
export IROOST_PRS=0 IROOST_POKEMON=off IROOST_SPOTIFY=off
SOCK=$T/sock/tmux.sock RT=$(command -v tmux)
# A stand-in that keeps tmux on this test's own socket (never the machine's default server).
printf '#!/bin/sh\nexec "%s" -S "%s" "$@"\n' "$RT" "$SOCK" >"$T/bin/tmux"; chmod +x "$T/bin/tmux"
PATH=$T/bin:$PATH; export PATH
# The tool under test is the Go binary: IROOST_BIN names one already built, else it is built here.
P=${IROOST_BIN:-$T/iroost}
[ -n "$IROOST_BIN" ] || (cd "$REPO" && go build -o "$P" ./cmd/iroost) || { echo "FAIL: go build ./cmd/iroost"; exit 1; }
tm() { "$RT" -S "$SOCK" -f /dev/null "$@"; }
mkdir -p "$HOME/.config/iroost/profiles"
printf 'type=local\nrepos=%s\nonly=%s\n' "$T/w" "$T/w" >"$HOME/.config/iroost/profiles/fx.conf"
for s in s1 s2; do tm new-session -d -s $s -c "$T/w" /bin/sh; tm set-option -t "=$s:" @iroost_agent term; done
S=$HOME/.cache/iroost
heading() { sed 's/\x1b\[[0-9;]*m//g' <"$T/out" | grep ' fx local '; }

"$P" list >"$T/out" 2>/dev/null || say "the first list failed"
[ "$(wc -l <"$S/raw-fx" | tr -d ' ')" = 2 ] || say "seed: want 2 rows, got $(wc -l <"$S/raw-fx")"
heading | grep -q 'online · 2' || say "seed: heading is not 'online · 2': '$(heading)'"
cp "$S/raw-fx" "$T/raw.seed"

chmod 000 "$T/sock"
"$P" list >"$T/out" 2>/dev/null || say "list failed with the socket refused"
chmod 700 "$T/sock"
cmp -s "$S/raw-fx" "$T/raw.seed" || say "socket refused: the last rows were replaced by: '$(cat "$S/raw-fx")'"
[ -e "$S/down-fx" ] || say "socket refused: the profile was not marked down"
heading | grep -q 'not answering · 2' || say "socket refused: heading is not 'not answering · 2': '$(heading)'"
grep -q 's1' "$T/out" && grep -q 's2' "$T/out" || say "socket refused: the last rows are not listed"

rm -f "$S/down-fx"
tm kill-server
"$P" list >"$T/out" 2>/dev/null || say "list failed with no server"
[ "$(grep -c . "$S/raw-fx")" = 0 ] || say "no server: want no rows, got '$(cat "$S/raw-fx")'"
[ -e "$S/down-fx" ] && say "no server: a machine with no tmux running was marked down"
heading | grep -q 'online · 0' || say "no server: heading is not 'online · 0': '$(heading)'"

# Never started (no socket file at all, as on a machine where tmux has not run yet): fresh and empty too.
rm -f "$SOCK"
"$P" list >"$T/out" 2>/dev/null || say "list failed with no socket"
[ -e "$S/down-fx" ] && say "no socket: a machine where tmux never ran was marked down"
heading | grep -q 'online · 0' || say "no socket: heading is not 'online · 0': '$(heading)'"

tm kill-server 2>/dev/null
rm -rf "$T"
[ $fail = 0 ] && echo ok
exit $fail
