o=$(exp "$2"); o=${o%/}
n=$(tmux list-sessions -F "#{pane_current_path}" 2>/dev/null | while read -r d; do
  if [ -n "$o" ]; then case $d in ("$o"|"$o"/*) ;; (*) continue ;; esac; fi; echo; done | wc -l | tr -d " ")
printf "%s %s\n" "$n" "$(ls -1 "$(exp "$1")" 2>/dev/null | wc -l | tr -d " ")"
