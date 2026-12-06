#!/bin/sh
# What a person sees typing iroost: bare, it suggests what to do; help lists everything; a typo says where to look.
P=$(cd "$(dirname "$0")/.." && pwd)/bin/iroost
fail=0
say() { echo "FAIL: $*"; fail=1; }
HOME=$(mktemp -d); export HOME; unset XDG_CONFIG_HOME XDG_CACHE_HOME

# iroost (no arguments): a short list of suggestions that names `iroost open`, exit 0.
out=$(zsh "$P" 2>&1); rc=$?
[ "$rc" = 0 ] || say "bare iroost: want rc 0 got $rc"
echo "$out" | grep -q 'iroost open' || say "bare iroost does not suggest 'iroost open'"
echo "$out" | grep -q 'iroost help' || say "bare iroost does not point to 'iroost help'"
[ "$(echo "$out" | wc -l)" -le 16 ] || say "bare iroost is a wall of text ($(echo "$out" | wc -l) lines), want <= 16"

# iroost help: every command, including the ones the suggestions leave out.
out=$(zsh "$P" help 2>&1); rc=$?
[ "$rc" = 0 ] || say "iroost help: want rc 0 got $rc"
echo "$out" | grep -q 'iroost remote on' || say "iroost help does not list 'remote on'"
echo "$out" | grep -q 'iroost splash' || say "iroost help does not list 'splash'"
echo "$out" | grep -q 'iroost close' || say "iroost help does not list 'close'"
[ "$(zsh "$P" --help 2>&1)" = "$out" ] || say "--help differs from help"

# iroost close with nothing open: says so, rc 0, and the machines' tmux sessions stay (it never touches them).
out=$(zsh "$P" close 2>&1); rc=$?
[ "$rc" = 0 ] || say "close: want rc 0 got $rc"
echo "$out" | grep -qi 'keep running' || say "close does not say the tmux sessions keep running: $out"

# iroost close ends a running panel/viewer process (here a stand-in with the same command line), not a bystander.
sh -c "exec -a 'zsh $P _viewer 4242' sleep 60" & v=$!
sleep 30 & b=$!
zsh "$P" close >/dev/null 2>&1; sleep 0.5
kill -0 $v 2>/dev/null && say "close left a viewer running" && kill $v
kill -0 $b 2>/dev/null || say "close killed a bystander"
kill $b 2>/dev/null

# iroost profile add (local): all three lookups in one go, the file written; remove takes it away.
mkdir -p "$HOME/r"
zsh "$P" profile add t1 --local --repos "$HOME/r" --claude /bin/sh >/dev/null 2>&1
grep -q '^claude=/bin/sh' "$HOME/.config/iroost/profiles/t1.conf" || say "profile add did not write the profile"
zsh "$P" profile remove t1 >/dev/null 2>&1; [ ! -e "$HOME/.config/iroost/profiles/t1.conf" ] || say "profile remove left the file"

# iroost start (local): a new terminal session really starts, and its tmux title is the session name.
# (A stray ' inside the single-quoted script sent to the machine once broke every new session.)
T_CLI=$(mktemp -d "${TMPDIR:-/tmp}/ir.XXXXXX")
SOCK_CLI=$T_CLI/tmux.sock
RT=$(command -v tmux)
mkdir -p "$T_CLI/bin"
printf '#!/bin/sh\nexec "%s" -S "%s" "$@"\n' "$RT" "$SOCK_CLI" >"$T_CLI/bin/tmux"; chmod +x "$T_CLI/bin/tmux"
zsh "$P" profile add t2 --local --repos "$HOME/r" --claude /bin/sh >/dev/null 2>&1
out=$(PATH="$T_CLI/bin:$PATH" IROOST_DIR="$HOME/r" zsh "$P" start t2 term clitest 2>&1); rc=$?
[ "$rc" = 0 ] || say "start: want rc 0 got $rc: $out"
echo "$out" | grep -q '^started' || say "start did not say 'started': $out"
[ "$("$RT" -S "$SOCK_CLI" show-options -v -t '=clitest:' set-titles-string 2>/dev/null)" = '#{session_name}' ] || say "start did not set the terminal title to the session name"
"$RT" -S "$SOCK_CLI" kill-server 2>/dev/null; rm -rf "$T_CLI"
zsh "$P" profile remove t2 >/dev/null 2>&1

# The panel never freezes on a reload: no fzf action waits for every machine (reload-sync does).
grep -v '^ *#' "$P" | grep -q 'reload-sync(' && say "an fzf action uses reload-sync: the sidebar freezes while machines answer"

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
zsh -c 'sleep 20; :' "$P" _panel 43 & live=$!
zsh "$P" _sweep >/dev/null 2>&1
kill $live 2>/dev/null; wait $live 2>/dev/null
[ -e "$C/43.mode" ] || say "_sweep deleted the files of a panel that is still open"
[ "$(cat "$C/pokemon/local/work" 2>/dev/null)" = 25 ] || say "_sweep deleted the Pokémon picked for a session"
[ -e "$C/pokemon-art/0025/term.png" ] || say "_sweep deleted the downloaded Pokémon art"
[ -e "$C/remote/session" ] || say "_sweep deleted the remote's files"
[ -e "$C/seen/local/work" ] && [ -e "$C/keylock" ] || say "_sweep deleted the alert state or the keyboard lock"
[ ! -e "$C/41.cache" ] || say "_sweep kept a panel's file from years ago"
[ -e "$C/42.cache" ] || say "_sweep deleted a panel's file from today"

# iroost nonsense: nothing on stdout, a pointer on stderr, rc 1.
out=$(zsh "$P" nonsense 2>/dev/null); rc=$?
[ "$rc" = 1 ] || say "unknown command: want rc 1 got $rc"
[ -z "$out" ] || say "unknown command wrote to stdout: $out"
zsh "$P" nonsense 2>&1 >/dev/null | grep -q "iroost help" || say "unknown command does not point to 'iroost help'"

# The old name is gone from everything it prints.
for a in "" help version doctor; do
  zsh "$P" $a 2>&1 | grep -qi 'lzr1' && say "'iroost $a' still prints the old name"
done

# iroost version: "iroost X.Y.Z".
zsh "$P" version | grep -Eq '^iroost [0-9]+\.[0-9]+\.[0-9]+' || say "version: want 'iroost X.Y.Z'"

rm -rf "$HOME"
[ $fail = 0 ] && echo ok
exit $fail
