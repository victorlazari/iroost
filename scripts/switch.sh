c=$(cat "$HOME/.cache/iroost-viewer/$1" 2>/dev/null)
tmux set-option -t "=$2:" window-size smallest 2>/dev/null || :
[ -n "$c" ] && tmux list-clients -F "#{client_tty}" | grep -qx "$c" && tmux switch-client -c "$c" -t "=$2" &&
  tmux refresh-client -c "$c" 2>/dev/null && echo switched
true
