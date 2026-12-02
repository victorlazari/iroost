#!/bin/sh
# The pull requests section's size as a share of the panel (layout.conf split=PERCENT): the section ends at the bottom
# of the panel and keeps its proportion when the panel is resized; a click on its heading holds it and the next click
# on a row drops it there; a double-click (or enter) on the heading cycles 25, 50, 75 and collapsed.
# Everything runs on a private tmux socket and a temp HOME: the tmux you work in is never touched.
P=$(cd "$(dirname "$0")/.." && pwd)/bin/iroost
fail=0
say() { echo "FAIL: $*"; fail=1; }
command -v tmux >/dev/null || { echo "skip: needs tmux"; exit 0; }
T=$(cd "$(mktemp -d)" && pwd -P); HOME=$T/home; export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME TMUX TMUX_PANE FZF_LINES
mkdir -p "$HOME/.local/bin" "$T/w/proj"
export IROOST_POKEMON=off IROOST_SPOTIFY=off IROOST_MOTION=off FZF_COLUMNS=70
SOCK=$T/tmux.sock RT=$(command -v tmux)
printf '#!/bin/sh\nexec "%s" -S "%s" "$@"\n' "$RT" "$SOCK" >"$HOME/.local/bin/tmux"; chmod +x "$HOME/.local/bin/tmux"
# iroost only appends $HOME/.local/bin to PATH: a tmux installed on the system would win over the stand-in and the test would
# read the default server. Putting it first here keeps the test on its own socket.
PATH="$HOME/.local/bin:$PATH"; export PATH
printf '#!/bin/sh\necho "$*" >>"%s/asks"\n' "$T" >"$HOME/.local/bin/curl"; chmod +x "$HOME/.local/bin/curl"
tm() { "$RT" -S "$SOCK" -f /dev/null "$@"; }
mkdir -p "$HOME/.config/iroost/profiles"
printf 'type=local\nrepos=%s\nonly=%s\n' "$T/w" "$T/w" >"$HOME/.config/iroost/profiles/fx.conf"
for n in one two; do tm new-session -d -s $n -c "$T/w/proj" "printf 'nothing\\n'; exec sleep 600"; done
sleep 0.4
S=$HOME/.cache/iroost LAYOUT=$HOME/.config/iroost/layout.conf
mkdir -p "$S"
# What the machine said (the panel never asks it here): two idle sessions.
for n in one two; do printf '%s\037idle\0370\0371\037\037\037/x\037\037\037\037\037\n' $n; done >"$S/raw-fx"
{ printf 'me\037gh\n'
  for n in 1 2 3 4 5 6; do printf 'org/repo\037%s\037Pull request %s\037https://x/pull/%s\037false\037b%s\037APPROVED\037SUCCESS\0372026-12-01T10:00:00Z\n' $n $n $n $n; done
} >"$S/prs"

# list FZF_LINES: the panel's rows as lines (the first is the summary line above the list)
list() { FZF_LINES=$1 IROOST_CACHED=1 zsh "$P" _list 1 2>/dev/null | tr '\0' '\n'; }
total() { list "$1" | tail -n +2 | wc -l | tr -d ' '; }                 # lines the list takes up
vis()   { list "$1" | grep -ac '^+pr/https'; }                           # pull request rows shown
split() { printf 'split=%s\n' "$1" >"$LAYOUT"; }

# 40 lines is 35 for the list (fzf's header and footer take the rest). The section ends at the bottom: its heading,
# two lines for each pull request shown, and the arrow rows. Collapsed (1) is the heading alone, at the bottom.
for c in "25 3" "50 6" "75 6" "1 0"; do
  set -- $c; split $1
  [ "$(vis 40)" = "$2" ] || say "split=$1 at 40 lines: want $2 pull request rows, got $(vis 40)"
  [ "$(total 40)" = 35 ] || say "split=$1 at 40 lines: the list should end at the bottom (35 lines), got $(total 40)"
done
# Resizing keeps the share: a taller panel shows what its share holds.
split 25
[ "$(vis 60)" = 6 ] || say "split=25 at 60 lines: want all 6 pull requests (13 of 55 lines), got $(vis 60)"
[ "$(total 60)" = 55 ] || say "split=25 at 60 lines: want the list to end at the bottom (55 lines), got $(total 60)"
# No split in layout.conf: the old gap and rows apply, whatever the height.
rm -f "$LAYOUT"
[ "$(vis 40)" = 6 ] || say "no split: want the 6 pull requests of the old layout, got $(vis 40)"
[ "$(total 40)" -lt 35 ] || say "no split: the list should not be stretched to the panel, got $(total 40) lines"
# Without a panel height (iroost list) the old layout applies too.
split 25
[ "$(IROOST_CACHED=1 zsh "$P" _list 1 2>/dev/null | tr '\0' '\n' | grep -ac '^+pr/https')" = 6 ] || say "split without a panel height: want the old layout"

# cycle: ¼ ½ ¾ collapsed, and again (the double-click and enter on the heading)
rm -f "$LAYOUT"
cyc() { FZF_LINES=40 zsh "$P" _layout 1 9 cycle +pr/ 2>/dev/null; sed -n 's/^split=//p' "$LAYOUT"; }
got=$(cyc; cyc; cyc; cyc; cyc); want='25
50
75
1
25'
[ "$got" = "$want" ] || say "cycle: want 25 50 75 1 25, got $(echo $got)"
split 38; [ "$(cyc)" = 50 ] || say "cycle from 38: want the next preset, 50"

# hold and drop: a click on the heading holds it (the heading says so), a click on a row drops it there
split 50; rm -f "$S/1.grab"
FZF_LINES=40 zsh "$P" _tap 1 +pr/ 9 2>/dev/null
[ -e "$S/1.grab" ] || say "click on the heading: it should be held"
list 40 | grep -aq 'held' || say "click on the heading: the heading should say it is held"
FZF_LINES=40 zsh "$P" _tap 1 +pr/ 9 2>/dev/null
[ ! -e "$S/1.grab" ] || say "second click on the heading: it should be let go"
[ "$(sed -n 's/^split=//p' "$LAYOUT")" = 50 ] || say "letting go on the heading must not move it"
list 40 >"$S/1.cache.t"; FZF_LINES=40 IROOST_CACHED=1 zsh "$P" _list 1 >"$S/1.cache" 2>/dev/null
FZF_LINES=40 zsh "$P" _tap 1 +pr/ 9 2>/dev/null
FZF_LINES=40 zsh "$P" _tap 1 fx/ 9 2>/dev/null
[ ! -e "$S/1.grab" ] || say "click on a row while held: it should be dropped"
[ "$(sed -n 's/^split=//p' "$LAYOUT")" = 100 ] || say "drop on the first row: the section starts at the top, want 100, got $(sed -n 's/^split=//p' "$LAYOUT")"
# Dropped on the first session's row (one profile row above it): 35 lines, 1 above, so 34 for the section
FZF_LINES=40 zsh "$P" _tap 1 +pr/ 9 2>/dev/null
FZF_LINES=40 zsh "$P" _tap 1 fx/one 9 2>/dev/null
got=$(sed -n 's/^split=//p' "$LAYOUT")
[ "$got" -ge 70 ] && [ "$got" -lt 100 ] || say "drop on the first session: want a share between 70 and 99, got $got"
# No panel height known: the hold is cancelled and nothing moves
split 50
env -u FZF_LINES zsh "$P" _tap 1 +pr/ 9 2>/dev/null
env -u FZF_LINES zsh "$P" _tap 1 fx/one 9 2>/dev/null
[ ! -e "$S/1.grab" ] || say "drop without a panel height: the hold should be cancelled"
[ "$(sed -n 's/^split=//p' "$LAYOUT")" = 50 ] || say "drop without a panel height must not move it"

# keys: shift-up and + make the section bigger, shift-down and - smaller, in steps of 5; the key that collapses toggles
split 50
FZF_LINES=40 zsh "$P" _layout 1 9 move-up +pr/ 2>/dev/null; [ "$(sed -n 's/^split=//p' "$LAYOUT")" = 55 ] || say "move-up: want 55"
FZF_LINES=40 zsh "$P" _layout 1 9 gap-dec +pr/ 2>/dev/null; [ "$(sed -n 's/^split=//p' "$LAYOUT")" = 50 ] || say "gap-dec: want 50"
FZF_LINES=40 zsh "$P" _layout 1 9 pr-toggle +pr/ 2>/dev/null; [ "$(sed -n 's/^split=//p' "$LAYOUT")" = 1 ] || say "pr-toggle: want collapsed (1)"
FZF_LINES=40 zsh "$P" _layout 1 9 pr-toggle +pr/ 2>/dev/null; [ "$(sed -n 's/^split=//p' "$LAYOUT")" = 50 ] || say "pr-toggle again: want 50"

tm kill-server 2>/dev/null   # this test's own socket (-S): never the tmux you work in
[ -n "$KEEP" ] && echo "kept $T" || rm -rf "$T"
[ $fail = 0 ] && echo ok
exit $fail
