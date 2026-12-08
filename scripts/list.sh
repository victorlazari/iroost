
  now=$(date +%s) us=$(printf "\037") host=$(hostname) only=$(exp "$1"); only=${only%/}
  nl="
" gits=
  # tmux escapes control characters in -F output, so its fields split on "|"; the task title comes last, where a "|"
  # inside it stays put. Session names cannot contain "|" (iroost refuses them).
  # No server running: no sessions, a fresh answer. A server that cannot be asked (its socket refuses this user, no
  # tmux at all) is a failure: the scan fails, so the profile keeps its last rows, stale, and no session counts as
  # ended. tmux says "error connecting to SOCKET (why)" for a missing socket and a refused one alike: the why tells.
  if ! tl=$(tmux list-sessions -F "#{session_name}|#{session_attached}|#{session_activity}|#{@rc_url}|#{@iroost_model}|#{pane_current_path}|#{@iroost_agent}|#{@iroost_state}|#{pane_title}" 2>&1); then
    case $tl in
      "no server running on "*|"error connecting to "*"(No such file or directory)") tl= ;;
      *) exit 1 ;;
    esac
  fi
  [ -n "$tl" ] || exit 0
  printf "%s\n" "$tl" |
  while IFS="|" read -r name att act url model dir agent hook title; do
    if [ -n "$only" ]; then case $dir in "$only"|"$only"/*) ;; *) continue ;; esac; fi
    # A plain terminal's screen is never read: capturing it is the scan's cost per session.
    full= screen=
    if [ "$agent" != term ]; then
      full=$(tmux capture-pane -p -J -t "=$name:" 2>/dev/null)
      screen=$(printf "%s\n" "$full" | tail -25)
    fi
    [ -z "$agent" ] && printf "%s" "$full" | grep -q "Antigravity CLI" && agent=agy
    if [ "$agent" = term ]; then
      # A plain terminal (no agent): nothing to read, it is always idle.
      st=idle model=shell title=
    elif [ "$agent" = opencode ]; then
      # opencode shows "esc interrupt" in its bottom bar while it works ("esc again to interrupt" after one Esc),
      # and its question dialog ends in "enter submit". It titles the terminal "OC | <session title>", or
      # "OpenCode" before it has one.
      if printf "%s" "$screen" | grep -qE "esc (again to )?interrupt"; then st=work
      elif printf "%s" "$screen" | grep -qE "enter submit|Permission required|opencode exited"; then st=wait
      else st=idle; fi
      title=${title#"OC | "}; [ "$title" = OpenCode ] && title=
    elif [ "$agent" = agy ]; then
      if printf "%s" "$screen" | grep -q "esc to interrupt"; then st=work
      elif printf "%s" "$screen" | grep -qE "enter Confirm|Enter to select|Do you want to|Would you like to proceed|agy exited"; then st=wait
      else st=idle; fi
      [ -n "$model" ] || model=agy
      title=$(printf "%s" "$title" | sed "s/^[^[:alnum:]]*//")
      case $title in "$host"|"$host".*|"Antigravity CLI"|"") title= ;; esac
      [ -n "$title" ] || title=$(printf "%s\n" "$full" | sed -n "s/^>[[:space:]]\{1,\}//p" | grep -v "^Yes, I trust this folder$" | tail -1)
    else
      if printf "%s" "$screen" | grep -q "esc to interrupt"; then st=work
      elif printf "%s" "$screen" | grep -qE "Enter to select|Do you want to|Would you like to proceed|Claude exited"; then st=wait
      else st=idle; fi
      # Claude Code's hooks keep @iroost_state (iroost starts it with them): their wait and idle win over the screen. A
      # work state the screen confirms, since Esc interrupts Claude without a Stop hook. Older sessions have none.
      case $hook in wait|idle) st=$hook ;; esac
      # Its exit is on screen only (no hook runs when the process is gone).
      printf "%s" "$screen" | grep -q "Claude exited" && st=wait
      # The newest link on screen wins: a resumed conversation gets a new one.
      new=$(printf "%s" "$full" | grep -o "https://claude.ai/code/session_[A-Za-z0-9]*" | tail -1)
      if [ -n "$new" ] && [ "$new" != "$url" ]; then url=$new; tmux set-option -t "=$name:" @rc_url "$url"; fi
      # Sessions iroost started carry their model; others show it in Claude Code's header.
      [ -n "$model" ] || model=$(printf "%s\n" "$full" | head -8 | grep -oE "Opus|Sonnet|Haiku|Fable" | head -1 | tr "A-Z" "a-z")
      # Claude titles the terminal with its current task, after a spinner glyph.
      title=$(printf "%s" "$title" | sed "s/^[^[:alnum:]]*//")
      case $title in "$host"|"$host".*|"Claude Code"|"") title= ;; esac
    fi
    branch= changed=
    # Git runs once per folder in a scan: $gits keeps "<newline>folder<US>branch<US>changed" for each folder seen
    # (none, or a failed lookup, keeps both empty). tmux escapes control characters, so a folder holds neither.
    case $gits in
      *"$nl$dir$us"*)
        g=${gits#*"$nl$dir$us"}; g=${g%%"$nl"*}; branch=${g%%"$us"*} changed=${g#*"$us"} ;;
      *)
        if [ -n "$dir" ] && b=$(git -C "$dir" branch --show-current 2>/dev/null); then
          branch=${b:-detached}; changed=$(git -C "$dir" status --porcelain 2>/dev/null | wc -l | tr -d " ")
        fi
        gits="$gits$nl$dir$us$branch$us$changed" ;;
    esac
    waitfor= detail=
    if [ $st = wait ]; then
      # The exit of this session's own agent only: Claude may well show "opencode exited" in its work.
      ex=Claude; [ "$agent" = opencode ] && ex=opencode; [ "$agent" = agy ] && ex=agy
      ex=$(printf "%s" "$screen" | grep -o "$ex exited" | tail -1)
      if [ -n "$ex" ]; then
        waitfor="$ex · Enter resumes"
        detail="$ex exited · Enter resumes"
      elif [ "$agent" = opencode ]; then
        # The question is the dialog's last non-empty line above its first option, inside a "┃" border.
        if printf "%s" "$screen" | grep -q "┃[[:space:]]*1\. "; then
          waitfor=$(printf "%s\n" "$screen" | sed -n "/┃[[:space:]]*1\. /q; p" | sed "s/┃//g; s/^[[:space:]]*//; s/[[:space:]]*$//" | grep . | tail -1)
        fi
        [ -n "$waitfor" ] || waitfor="waiting on you"
        detail=$(printf "%s\n" "$screen" | grep "┃" | sed "s/┃//g; s/^[[:space:]]*//; s/[[:space:]]*$//" | grep -vE "^$|^Build |enter submit|esc dismiss" | tail -4 | tr "\n" "\r" | sed "s/\r$//; s/\r/ · /g")
        [ -n "$detail" ] || detail=$waitfor
      else
        waitfor=$(printf "%s\n" "$screen" | grep -E "Do you want|Would you like|trust the contents|\?[[:space:]│]*$" | tail -1 | sed "s/^[[:space:]│╭╰|]*//; s/[[:space:]│╮╯|]*$//")
        [ -n "$waitfor" ] || waitfor="waiting on you"
        detail=$(printf "%s\n" "$screen" | grep -vE "[▀▄█▌▐░▒▓]" | sed "s/^[[:space:]│╭╰╭╮╯─━>❯]*//; s/[[:space:]│╮╯─━]*$//" | grep -vE "^$|^📁|^🧠|^⏵⏵|^(Sonnet|Opus|Haiku|Fable|Gemini) |^Antigravity CLI|Type your message|Shift\+Tab to change mode|auto-edit is on|plan mode is on|Navigate · enter Confirm|Enter to select|Esc to cancel|No, exit" | tail -4 | tr "\n" "\r" | sed "s/\r$//; s/\r/ · /g")
        [ -n "$detail" ] || detail=$waitfor
      fi
    elif [ $st = idle ] && [ "$agent" != term ]; then
      last=$(printf "%s\n" "$screen" | grep -vE "[▀▄█▌▐░▒▓]" | sed "s/^[[:space:]│╭╰╭╮╯─━>❯⏺✻┃╹]*//; s/[[:space:]│╮╯─━]*$//" | grep -vE "^$|^📁|^🧠|^⏵⏵|^(Sonnet|Opus|Haiku|Fable|Gemini|DeepSeek|Build) |^(Cooked|Worked|Churned|Baked|Sautéed|Brewed|Crunched|Cogitated) for |^Antigravity CLI|Type your message|Shift\+Tab to change mode|auto-edit is on|plan mode is on" | tail -2 | tr "\n" "\r" | sed "s/\r$//; s/\r/ · /g")
      if [ -n "$title" ] && [ -n "$last" ] && [ "$title" != "$last" ]; then detail="$title — $last"
      elif [ -n "$last" ]; then detail=$last
      else detail=$title; fi
    fi
    printf "%s$us%s$us%s$us%s$us%s$us%s$us%s$us%s$us%s$us%s$us%s$us%s\n" "$name" "$st" "$att" "$((now - act))" "$url" "$model" "$dir" "$title" "$branch" "$changed" "$waitfor" "$detail"
  done
