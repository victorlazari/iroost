n=$1 i=1; while tmux has-session -t "=$n" 2>/dev/null; do i=$((i + 1)); n=$1-$i; done; printf %s "$n"
