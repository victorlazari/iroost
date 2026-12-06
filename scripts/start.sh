name=$1 cmd=$2 root=$(exp "$3") repos=$(exp "$4")
if tmux has-session -t "=$name" 2>/dev/null; then echo "already running"; exit 0; fi
dir=$root inrepo=
if [ -n "$7" ] && [ -d "$(exp "$7")" ]; then dir=$(exp "$7") inrepo=1  # a folder asked for: the one of a running session
else
  # A session about a pull request, REPO-prN, opens in REPO; a second one in the same folder, NAME-2, in NAME's.
  base=${name%-[0-9]*}
  for c in "$name" "${name%-pr*}" "$base" "${base%-pr*}"; do
    if [ -n "$c" ] && [ -n "$repos" ] && [ -d "$repos/$c" ]; then dir=$repos/$c inrepo=1; break; fi
  done
fi
[ -d "$dir" ] || dir=$HOME
echo "folder: $dir"
if [ -n "$cmd" ]; then tmux new-session -d -s "$name" -c "$dir" -x 200 -y 50 "$cmd" || exit 1
else tmux new-session -d -s "$name" -c "$dir" -x 200 -y 50 || exit 1; fi
tmux set-option -t "=$name:" window-size smallest 2>/dev/null || :
tmux set-option -t "=$name:" set-titles on 2>/dev/null; tmux set-option -t "=$name:" set-titles-string "#{session_name}" 2>/dev/null
tmux set-option -t "=$name:" @iroost_model "$5"
if [ "$6" = term ]; then tmux set-option -t "=$name:" @iroost_agent term; echo started; exit 0; fi
# opencode asks no folder trust and has no Remote Control link: started once it outlives its first 2s.
if [ "$6" = opencode ]; then
  tmux set-option -t "=$name:" @iroost_agent opencode; sleep 2
  if ! tmux has-session -t "=$name" 2>/dev/null || tmux capture-pane -p -J -t "=$name:" | grep -q "opencode exited"
  then echo "opencode exited right after start"; exit 1; fi
  echo started; exit 0
fi
if [ "$6" = agy ]; then
  tmux set-option -t "=$name:" @iroost_agent agy
  trusted= i=0
  while [ $i -lt 15 ]; do
    i=$((i + 1)); sleep 1
    if ! tmux has-session -t "=$name" 2>/dev/null || tmux capture-pane -p -J -t "=$name:" | grep -q "agy exited"
    then echo "agy exited right after start"; exit 1; fi
    screen=$(tmux capture-pane -p -J -t "=$name:")
    # First run in a repository: agy asks whether to trust the folder, defaulting to "Yes, I trust this folder".
    if [ -n "$inrepo" ] && [ -z "$trusted" ] && printf "%s" "$screen" | grep -q "Yes, I trust this folder"; then
      tmux send-keys -t "=$name:" Enter; trusted=1; echo "trusted the repository folder (first run)"; continue
    fi
    if printf "%s" "$screen" | grep -q "Antigravity CLI"; then echo started; exit 0; fi
  done
  echo started; exit 0
fi
trusted= i=0
while [ $i -lt 15 ]; do
  i=$((i + 1)); sleep 1
  tmux has-session -t "=$name" 2>/dev/null || { echo "claude exited right after start"; exit 1; }
  screen=$(tmux capture-pane -p -J -t "=$name:")
  # First run in a repository: Claude asks whether to trust the folder, defaulting to "No, exit".
  if [ -n "$inrepo" ] && [ -z "$trusted" ] && printf "%s" "$screen" | grep -q "Yes, I trust this folder"; then
    tmux send-keys -t "=$name:" Down Enter; trusted=1; echo "trusted the repository folder (first run)"; continue
  fi
  url=$(printf "%s" "$screen" | grep -o "https://claude.ai/code/session_[A-Za-z0-9]*" | tail -1)
  if [ -n "$url" ]; then tmux set-option -t "=$name:" @rc_url "$url"; echo "remote control: $url"; exit 0; fi
done
echo "started (Remote Control link not shown yet)"
