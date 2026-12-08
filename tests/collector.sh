#!/bin/sh
# The session scan (scripts/list.sh, through `iroost list`) on a real tmux server of its own: a plain terminal's screen is not read, and Git
# runs once per folder however many sessions share it, while every row still shows its own branch and changes.
REPO=$(cd "$(dirname "$0")/.." && pwd)
fail=0
say() { echo "FAIL: $*"; fail=1; }
command -v tmux >/dev/null && command -v git >/dev/null && command -v go >/dev/null || { echo "skip: needs tmux, git and go"; exit 0; }
# Go keeps its caches under HOME: they are named before HOME changes, so building iroost downloads nothing again.
if command -v go >/dev/null; then
  GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE); export GOPATH GOCACHE GOMODCACHE
fi
T=$(cd "$(mktemp -d)" && pwd -P); HOME=$T/home; export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME TMUX TMUX_PANE
mkdir -p "$HOME" "$T/bin"
export IROOST_PRS=0 IROOST_POKEMON=off IROOST_SPOTIFY=off
SOCK=$T/tmux.sock CALLS=$T/calls RT=$(command -v tmux) RG=$(command -v git)
# Stand-ins that count calls and keep tmux on this test's own socket (never the machine's default server).
printf '#!/bin/sh\nprintf "tmux %%s\\n" "$1" >>"%s"; exec "%s" -S "%s" "$@"\n' "$CALLS" "$RT" "$SOCK" >"$T/bin/tmux"
printf '#!/bin/sh\n[ "$1" = -C ] && printf "git %%s %%s\\n" "$3" "$2" >>"%s"; exec "%s" "$@"\n' "$CALLS" "$RG" >"$T/bin/git"
chmod +x "$T/bin/tmux" "$T/bin/git"
PATH=$T/bin:$PATH; export PATH
# The tool under test is the Go binary: IROOST_BIN names one already built, else it is built here.
P=${IROOST_BIN:-$T/iroost}
[ -n "$IROOST_BIN" ] || (cd "$REPO" && go build -o "$P" ./cmd/iroost) || { echo "FAIL: go build ./cmd/iroost"; exit 1; }
tm() { "$RT" -S "$SOCK" -f /dev/null "$@"; }

# main: a clean repository; wt: a linked worktree of it, detached, with one new file; plain: no repository at all.
W=$T/w; mkdir -p "$W/main" "$W/plain"
g() { "$RG" -C "$W/main" -c user.name=t -c user.email=t@t "$@" >/dev/null 2>&1; }
g init -q -b trunk; g commit -q --allow-empty -m one; g worktree add -q --detach "$W/wt"
: >"$W/wt/new"
mkdir -p "$HOME/.config/iroost/profiles"
printf 'type=local\nrepos=%s\nonly=%s\n' "$W" "$W" >"$HOME/.config/iroost/profiles/fx.conf"

term() { tm new-session -d -s "$1" -c "$2" /bin/sh; tm set-option -t "=$1:" @iroost_agent term; }
term m1 "$W/main"; term m2 "$W/main"; term m3 "$W/main"
term w1 "$W/wt"
term p1 "$W/plain"; term p2 "$W/plain"
# gone: a folder removed under its sessions; Git fails there, and the rows say nothing rather than something wrong.
mkdir "$W/gone"; term x1 "$W/gone"; term x2 "$W/gone"
# An untagged session is read as an agent: its screen must still be captured and classified.
tm new-session -d -s a1 -c "$W/wt" "printf 'esc to interrupt\\n'; exec sleep 600"
# hooked: Claude's hooks keep @iroost_state; it wins over the screen for wait and idle, a work state is the screen's to
# confirm (Esc interrupts Claude and no Stop hook fires), and an agent without hooks never reads it.
hk() { tm new-session -d -s "$1" -c "$W/wt" "printf '$2\\n'; exec sleep 600"; tm set-option -t "=$1:" @iroost_state "$3"; }
hk h1 'esc to interrupt' idle; hk h2 'nothing' wait; hk h3 'esc to interrupt' work; hk h4 'nothing' work
hk h5 'Claude exited' idle; hk h6 'nothing' bogus
hk h7 'nothing' wait; tm set-option -t =h7: @iroost_agent agy
sleep 0.3
rm -rf "$W/gone"

: >"$CALLS"
"$P" list >/dev/null 2>"$T/err" || say "list failed: $(cat "$T/err")"
R=$HOME/.cache/iroost/raw-fx
[ -r "$R" ] || say "no raw rows written"
# row NAME: "state branch changed" of NAME's record (fields 2, 9 and 10).
row() { awk -F "$(printf '\037')" -v n="$1" '$1 == n { print $2 " " $9 " " $10 }' "$R"; }
for s in m1 m2 m3; do [ "$(row $s)" = "idle trunk 0" ] || say "$s: want 'idle trunk 0' got '$(row $s)'"; done
[ "$(row w1)" = "idle detached 1" ] || say "w1: want 'idle detached 1' got '$(row w1)'"
[ "$(row a1)" = "work detached 1" ] || say "a1: want 'work detached 1' got '$(row a1)'"
for s in p1 p2 x1 x2; do [ "$(row $s)" = "idle  " ] || say "$s: want no branch and no count got '$(row $s)'"; done
st() { awk -F "$(printf '\037')" -v n="$1" '$1 == n { print $2 }' "$R"; }
for c in "h1 idle" "h2 wait" "h3 work" "h4 idle" "h5 wait" "h6 idle" "h7 idle"; do
  set -- $c; [ "$(st "$1")" = "$2" ] || say "$1: want $2 got '$(st "$1")'"
done
[ "$(wc -l <"$R" | tr -d ' ')" = 16 ] || say "want 16 rows got $(wc -l <"$R")"

n() { grep -c "$1" "$CALLS"; }
[ "$(n '^tmux capture-pane')" = 8 ] || say "want 8 pane captures (the agents only) got $(n '^tmux capture-pane')"
[ "$(n '^git branch')" = 4 ] || say "want 4 branch lookups (one per folder) got $(n '^git branch')"
[ "$(n '^git status')" = 2 ] || say "want 2 status runs (one per repository folder) got $(n '^git status')"
[ "$(n "^git status $W/main\$")" = 1 ] && [ "$(n "^git status $W/wt\$")" = 1 ] ||
  say "a worktree's status was taken from another folder's: $(grep '^git status' "$CALLS" | tr '\n' ';')"

tm kill-server 2>/dev/null
rm -rf "$T"
[ $fail = 0 ] && echo ok
exit $fail
