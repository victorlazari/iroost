tmux send-keys -t "=$1:" Escape
if [ "$2" = opencode ] || [ "$(tmux show-options -qv -t "=$1:" @iroost_agent)" = opencode ]; then
  sleep 0.3; tmux send-keys -t "=$1:" Escape; fi
