printf "reach=ok\n"
printf "tmux=%s\n" "$(command -v tmux || echo missing)"
c=$(exp "$1"); case $c in */*) [ -x "$c" ] || c=missing ;; *) c=$(command -v "$c" || echo missing) ;; esac
printf "claude=%s\n" "$c"
c=$(exp "$5"); case $c in */*) [ -x "$c" ] || c= ;; *) c=$(command -v "$c" || { [ -x "$HOME/.local/bin/agy" ] && echo "$HOME/.local/bin/agy"; }) ;; esac
printf "agy=%s\n" "${c:-not installed (agy sessions unavailable)}"
c=$(exp "$4"); case $c in */*) [ -x "$c" ] || c= ;; *) c=$(command -v "$c") ;; esac
printf "opencode=%s\n" "${c:-not installed (opencode sessions unavailable)}"
r=$(exp "$2"); [ -d "$r" ] && printf "repos=%s (%s folders)\n" "$r" "$(ls -1 "$r" | wc -l | tr -d " ")" || printf "repos=%s missing\n" "$r"
o=$(exp "$3"); [ -d "$o" ] && printf "root=%s\n" "$o" || printf "root=%s missing\n" "$o"
