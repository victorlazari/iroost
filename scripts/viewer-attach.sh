tmux has-session -t "=$2" 2>/dev/null || exit 3
d="$HOME/.cache/iroost-viewer"; mkdir -p "$d"
# A link that died leaves this panel's last client attached until sshd notices, holding the session to its size.
# Let go of it first: only when tty and process are both the ones recorded.
o=$(cat "$d/$1" 2>/dev/null); op=$(cat "$d/$1.pid" 2>/dev/null)
[ -n "$o" ] && [ -n "$op" ] && tmux list-clients -F '#{client_tty} #{client_pid}' 2>/dev/null | grep -qx "$o $op" &&
  tmux detach-client -t "$o" 2>/dev/null
tty >"$d/$1"; echo $$ >"$d/$1.pid"
