#!/bin/sh
# The status glyph in front of each session (chevron run): what the panel draws for working, needs-you, answered,
# idle and exited sessions. They hold still unless IROOST_MOTION=on asks for motion (then IROOST_TICK picks the frame):
# moving them reloads the list several times a second, and fzf drops keys and clicks during a reload.
P=$(cd "$(dirname "$0")/.." && pwd)/bin/iroost
fail=0
say() { echo "FAIL: $*"; fail=1; }
command -v tmux >/dev/null || { echo "skip: needs tmux"; exit 0; }
T=$(cd "$(mktemp -d)" && pwd -P); HOME=$T/home; export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME TMUX TMUX_PANE IROOST_TICK IROOST_MOTION
mkdir -p "$HOME/.local/bin" "$T/w/proj"
export IROOST_PRS=0 IROOST_POKEMON=off IROOST_SPOTIFY=off
SOCK=$T/tmux.sock RT=$(command -v tmux)
# iroost puts $HOME/.local/bin first on PATH, so the stand-in that keeps tmux on this test's own socket lives there.
printf '#!/bin/sh\nexec "%s" -S "%s" "$@"\n' "$RT" "$SOCK" >"$HOME/.local/bin/tmux"; chmod +x "$HOME/.local/bin/tmux"
# iroost only appends $HOME/.local/bin to PATH: a tmux installed on the system would win over the stand-in and the test would
# read the default server. Putting it first here keeps the test on its own socket.
PATH="$HOME/.local/bin:$PATH"; export PATH
tm() { "$RT" -S "$SOCK" -f /dev/null "$@"; }
mkdir -p "$HOME/.config/iroost/profiles"
printf 'type=local\nrepos=%s\nonly=%s\n' "$T/w" "$T/w" >"$HOME/.config/iroost/profiles/fx.conf"
agent() { tm new-session -d -s "$1" -c "$T/w/proj" "printf '$2\\n'; exec sleep 600"; }
agent busy 'esc to interrupt'
agent ask 'Do you want to'
agent gone 'Claude exited'
tm new-session -d -s calm -c "$T/w/proj" /bin/sh; tm set-option -t "=calm:" @iroost_agent term
agent read 'nothing running'
sleep 0.4
mkdir -p "$HOME/.cache/iroost/unread/fx"; printf done >"$HOME/.cache/iroost/unread/fx/read"

# l1 TICK NAME: the first line of NAME's card, colors stripped, after the tab.
l1() { IROOST_TICK=$1 zsh "$P" _list 1 2>/dev/null | tr '\0' '\n' | sed 's/\x1b\[[0-9;]*m//g' | grep -a "^fx/$2	" | sed 's/^[^	]*	//'; }
want() { case "$(l1 "$1" "$2")" in " $3 $2"*) ;; *) say "tick $1, $2: want ' $3 $2…' got '$(l1 "$1" "$2")'" ;; esac; }
# Still by default, and with IROOST_MOTION=off: every frame is the first one.
want 7 busy '▸▹▹'; want 3 ask  '❯  '
export IROOST_MOTION=off
want 7 busy '▸▹▹'; want 3 ask  '❯  '
export IROOST_MOTION=on
want 0 busy '▸▹▹'; want 1 busy '▹▸▹'; want 2 busy '▹▹▸'; want 3 busy '▸▹▹'
want 0 ask  '❯  '; want 3 ask  '   '; want 6 ask  '❯  '
want 0 gone '✕  '
want 0 calm '·  '
case "$(l1 0 read)" in ' ✓   ✱ read'*) ;; *) say "read: want the answered glyph and the unread mark, got '$(l1 0 read)'" ;; esac

# _anim, with IROOST_MOTION=on: while a session works it asks the panel (fzf's port) for a cached redraw, several a
# second; with none working it asks for nothing. Without IROOST_MOTION=on it never asks. A curl stand-in records the asks.
printf '#!/bin/sh\necho "$*" >>"%s/asks"\n' "$T" >"$HOME/.local/bin/curl"; chmod +x "$HOME/.local/bin/curl"
S=$HOME/.cache/iroost; mkdir -p "$S"; rm -f "$S"/raw-*
asks() { : >"$T/asks"; FZF_API_KEY=k zsh "$P" _anim 7 4321; sleep 1.3; wc -l <"$T/asks" | tr -d ' '; }
printf 'a\037idle\0370\0371\037\037\037/x\037\037\037\037\037\n' >"$S/raw-fx"
[ "$(asks)" = 0 ] || say "_anim asked for redraws with nothing working"
printf 'a\037work\0370\0371\037\037\037/x\037\037\037\037\037\n' >"$S/raw-fx"
n=$(asks); [ "$n" -ge 2 ] || say "_anim: want 2 or more redraws in 1.3s with a session working, got $n"
grep -q 'reload(IROOST_CACHED=1 IROOST_TICK=[0-9]' "$T/asks" || say "_anim: the ask is not a cached reload: $(head -1 "$T/asks")"
: >"$S/7.quit"; sleep 0.5; : >"$T/asks"; sleep 0.8
[ ! -s "$T/asks" ] || say "_anim kept asking after the panel quit"
rm -f "$S/7.quit"
IROOST_MOTION=off; export IROOST_MOTION
[ "$(asks)" = 0 ] || say "_anim ran with IROOST_MOTION=off"
unset IROOST_MOTION
[ "$(asks)" = 0 ] || say "_anim ran without IROOST_MOTION=on: the list reloads 4 times a second by default"

tm kill-server 2>/dev/null
rm -rf "$T"
[ $fail = 0 ] && echo ok
exit $fail
