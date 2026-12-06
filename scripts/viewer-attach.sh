tmux has-session -t "=$2" 2>/dev/null || exit 3
mkdir -p "$HOME/.cache/iroost-viewer" && tty >"$HOME/.cache/iroost-viewer/$1"
