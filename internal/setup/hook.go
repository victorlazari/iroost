package setup

import "strings"

// The lines setup adds to a shell's startup file sit between these two. install.sh used the same pair, and an
// older one before the tool was renamed: --undo removes either.
const (
	hookBegin = "# >>> iroost >>>"
	hookEnd   = "# <<< iroost <<<"
)

var oldHooks = [][2]string{{hookBegin, hookEnd}, {"# >>> lzr1-panel >>>", "# <<< lzr1-panel <<<"}}

// hookBlock is what "Start iroost when I open my terminal" adds: iroost on the PATH, the cl- shortcuts, and
// `iroost open` in the first terminal. It is read by zsh and by bash.
const hookBlock = hookBegin + `
# Added by iroost setup. "iroost setup --undo" removes these lines.
case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) export PATH="$HOME/.local/bin:$PATH" ;; esac
# cl-<profile>-opus / -sonnet / -agy / -opencode NAME: start a session on a
# profile without opening iroost
for _p in "${XDG_CONFIG_HOME:-$HOME/.config}"/iroost/profiles/*.conf; do
  [ -e "$_p" ] || continue; _p=${_p##*/}; _p=${_p%.conf}
  eval "cl-$_p-opus() { iroost start $_p opus \"\$@\"; }; cl-$_p-sonnet() { iroost start $_p sonnet \"\$@\"; }"
  eval "cl-$_p-agy() { iroost start $_p agy \"\$@\"; }; cl-$_p-opencode() { iroost start $_p opencode \"\$@\"; }"
done; unset _p
# cl-opus / cl-sonnet / cl-agy / cl-opencode [args]: an assistant in a new
# tmux session in this folder. Your own, defined earlier in this file, wins.
type cl-opus >/dev/null 2>&1 || function cl-opus { iroost run --model opus "$@"; }
type cl-sonnet >/dev/null 2>&1 || function cl-sonnet { iroost run --model sonnet "$@"; }
type cl-agy >/dev/null 2>&1 || function cl-agy { iroost run --agy "$@"; }
type cl-opencode >/dev/null 2>&1 || function cl-opencode { iroost run --opencode "$@"; }
# Opens iroost in the first terminal you open. IROOST_PANEL=0 turns it off.
case $- in *i*)
  if [ -t 1 ] && [ -z "$TMUX" ] && [ -z "$SSH_CONNECTION" ] && [ "$TERM_PROGRAM" != vscode ] &&
     [ "${IROOST_PANEL:-1}" != 0 ] && ! pgrep -f "iroost _panel" >/dev/null 2>&1; then
    iroost open
  fi ;;
esac
` + hookEnd + "\n"

// hookLines counts the lines of a file that sit between a pair of markers, the markers included.
func hookLines(text string) int {
	_, n := withoutHook(text)
	return n
}

// withoutHook is text without the lines between each pair of markers, and how many lines that took away. Every
// other line stays as it was.
func withoutHook(text string) (rest string, removed int) {
	var keep []string
	end := ""
	for _, line := range strings.SplitAfter(text, "\n") {
		bare := strings.TrimRight(line, "\r\n")
		switch {
		case end != "":
			removed++
			if bare == end {
				end = ""
			}
			continue
		case line == "":
			continue
		}
		if e := closing(bare); e != "" {
			end = e
			removed++
			continue
		}
		keep = append(keep, line)
	}
	return strings.Join(keep, ""), removed
}

// closing is the marker that ends the block line begins; empty when line begins none.
func closing(line string) string {
	for _, pair := range oldHooks {
		if line == pair[0] {
			return pair[1]
		}
	}
	return ""
}

// withHook is text with the block at its end, once: an earlier block is replaced.
func withHook(text string) string {
	rest, _ := withoutHook(text)
	if rest != "" && !strings.HasSuffix(rest, "\n") {
		rest += "\n"
	}
	return rest + hookBlock
}

// startupFile is the file a shell reads when a terminal opens; empty for a shell setup does not know.
func startupFile(shell, home string) string {
	switch shell[strings.LastIndex(shell, "/")+1:] {
	case "zsh":
		return home + "/.zshrc"
	case "bash":
		return home + "/.bashrc"
	}
	return ""
}

// setting reads KEY from KEY=value lines; ok is false when no line sets it.
func setting(text, key string) (value string, ok bool) {
	for _, line := range strings.Split(text, "\n") {
		if k, v, found := strings.Cut(line, "="); found && k == key {
			value, ok = v, true
		}
	}
	return value, ok
}

// withSetting is text with KEY=value, replacing the line that set it or adding one.
func withSetting(text, key, value string) string {
	var out []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if k, _, found := strings.Cut(line, "="); (found && k == key) || line == "" {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(append(out, key+"="+value), "\n") + "\n"
}
