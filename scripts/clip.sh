tmux set -g window-size smallest 2>/dev/null
tmux set -s set-clipboard on 2>/dev/null
tmux set -s "terminal-features[90]" "*:clipboard" 2>/dev/null
c=; command -v pbcopy >/dev/null 2>&1 && c=pbcopy
[ -n "$c" ] && tmux set-hook -g pane-set-clipboard "run-shell -b \"tmux save-buffer - | $c\"" 2>/dev/null
for t in copy-mode copy-mode-vi; do
  tmux bind -T $t MouseDragEnd1Pane send -X copy-pipe-no-clear $c 2>/dev/null
  tmux bind -T $t C-c send -X copy-pipe-and-cancel $c 2>/dev/null
done
