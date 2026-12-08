# Colors every pane of the sessions named in $3... with a theme: $1 is the pane's style ("bg=#rrggbb,fg=#rrggbb"),
# $2 its sixteen colors separated by spaces. "-" for both gives the panes the terminal's own colors back. Only these
# panes' options change: never the server, a session or a window. A session that is gone is skipped. tmux reads
# every change at once (source-file), so a machine with many sessions is one call.
style=$1 palette=$2
shift 2
# What reaches tmux is checked first: a style of two #rrggbb colors and sixteen #rrggbb colors, or "-" and "-".
case $style in
  -) [ "$palette" = - ] || { echo "pane-theme: \"-\" takes \"-\" for colors" >&2; exit 2; } ;;
  bg=\#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f],fg=\#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f])
    n=0
    for c in $palette; do
      case $c in \#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]) n=$((n + 1)) ;; *) echo "pane-theme: not a color: $c" >&2; exit 2 ;; esac
    done
    [ "$n" = 16 ] || { echo "pane-theme: $n colors, not 16" >&2; exit 2; } ;;
  *) echo "pane-theme: not a style: $style" >&2; exit 2 ;;
esac
cmds=
for name in "$@"; do
  for pane in $(tmux list-panes -s -t "=$name:" -F "#{pane_id}" 2>/dev/null); do
    if [ "$style" = - ]; then
      cmds="${cmds}set-option -p -u -t $pane window-style
set-option -p -u -t $pane pane-colours
"
      continue
    fi
    cmds="${cmds}set-option -p -t $pane window-style \"$style\"
"
    i=0
    for c in $palette; do
      cmds="${cmds}set-option -p -t $pane pane-colours[$i] \"$c\"
"
      i=$((i + 1))
    done
  done
done
[ -n "$cmds" ] || exit 0
printf "%s" "$cmds" | tmux source-file -
