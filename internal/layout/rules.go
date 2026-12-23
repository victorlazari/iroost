package layout

import (
	"regexp"
	"strconv"
	"strings"
)

// sizes are the layout's widths.
type sizes struct {
	panelW int // the panel's columns
	narrow int // a tmux layout under this many columns shows one pane at a time; 0: never
}

// settings reads the widths. The panel is 56 columns, and 66 when no width is asked for and sprites can be drawn
// (a sprite takes 10): the theme is sprite (IROOST_POKEMON, else saved, the menu's choice, else sprite), the terminal
// draws pictures or half blocks are forced, and there is something to cut the art with. has reports whether any of
// the programs it is given is on PATH.
func settings(getenv func(string) string, saved string, has func(...string) bool) sizes {
	s := sizes{panelW: 56}
	if n, err := strconv.Atoi(getenv("IROOST_PANEL_WIDTH")); err == nil && n > 0 {
		s.panelW = n
	} else if sprites(getenv, saved) && has("curl") && has("magick", "convert") {
		s.panelW = 66
	}
	s.narrow = s.panelW + 30
	if n, err := strconv.Atoi(getenv("IROOST_NARROW")); err == nil && n >= 0 {
		s.narrow = n
	}
	return s
}

func sprites(getenv func(string) string, saved string) bool {
	mode := getenv("IROOST_POKEMON")
	if mode == "" {
		mode = strings.TrimSpace(saved)
	}
	if mode != "" && mode != "sprite" {
		return false
	}
	switch getenv("IROOST_POKEMON_IMAGES") {
	case "0", "1", "halfblocks":
		return true
	}
	return getenv("TMUX") == "" && pictures(getenv)
}

// pictures: the terminal draws real images (Kitty graphics).
func pictures(getenv func(string) string) bool {
	return isGhostty(getenv) || getenv("KITTY_WINDOW_ID") != ""
}

func isGhostty(getenv func(string) string) bool {
	return getenv("TERM_PROGRAM") == "ghostty" || getenv("GHOSTTY_RESOURCES_DIR") != ""
}

// ---- Ghostty --------------------------------------------------------------------------------------------------------

// tell is the AppleScript that has Ghostty do body. It reaches osascript on stdin, not on the command line, where
// any process could read the variables genv passes.
func tell(body string) string { return "tell application \"Ghostty\"\n" + body + "\nend tell\n" }

// quoted is s inside an AppleScript string.
func quoted(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// passed are the variables a new Ghostty surface is handed.
var passed = []string{"GITHUB_TOKEN", "GH_TOKEN", "GH_HOST", "IROOST_CONFIG", "IROOST_PRS", "IROOST_MENU_BUTTON",
	"IROOST_PANEL_WIDTH", "IROOST_NOTIFY", "IROOST_SOUND", "IROOST_MOTION", "IROOST_POKEMON", "IROOST_POKEMON_IMAGES",
	"IROOST_SPOTIFY", "IROOST_COLORS", "IROOST_CLICK_FOCUS"}

// genv is the AppleScript line that hands a new Ghostty surface (into cfg) the variables a bare login shell lacks:
// Ghostty starts a split's command without your shell's startup files, so a token set there (gh's GITHUB_TOKEN, say)
// would be missing and the pull requests would fall back to your SSH key's public ones.
func genv(getenv func(string) string) string {
	var kv []string
	for _, name := range passed {
		if v := getenv(name); v != "" {
			kv = append(kv, `"`+name+"="+quoted(v)+`"`)
		}
	}
	if len(kv) == 0 {
		return ""
	}
	return "set environment variables of cfg to {" + strings.Join(kv, ", ") + "}"
}

// surface starts the script of a new Ghostty surface that runs command.
func surface(command string, getenv func(string) string) string {
	return "set cfg to new surface configuration\nset command of cfg to \"" + quoted(command) + "\"\n" + genv(getenv) + "\n"
}

// split is the script that splits terminal term on side (left: the panel; right: a new viewer), runs command in the
// new pane and returns its id.
func split(term, side, command string, getenv func(string) string) string {
	return surface(command, getenv) + "set p to split (terminal id \"" + quoted(term) + "\") direction " + side +
		" with configuration cfg\nreturn id of p"
}

// newTab is the script that runs command in a new tab of the front window.
func newTab(command string, getenv func(string) string) string {
	return surface(command, getenv) + "new tab in front window with configuration cfg"
}

// closeTerminalWindow is the AppleScript that closes the macOS Terminal window on tty, unless it has other tabs.
func closeTerminalWindow(tty string) string {
	return "tell application \"Terminal\"\n  repeat with w in windows\n    if (count of tabs of w) is 1 and tty of tab 1 of w is \"" +
		quoted(tty) + "\" then close w\n  end repeat\nend tell\n"
}

// appOf is the Mac app that shows a panel laid out as mode, started in terminal term (TERM_PROGRAM); empty when not
// known. Only names from this table ever reach `open -a`.
func appOf(mode, term string) string {
	switch mode {
	case "ghostty":
		return "Ghostty"
	case "tmux":
		return map[string]string{"Apple_Terminal": "Terminal", "iTerm.app": "iTerm", "ghostty": "Ghostty",
			"WezTerm": "WezTerm"}[term]
	}
	return ""
}

// raiseTerminalWindow is the AppleScript that brings the macOS Terminal window and tab on tty forward.
func raiseTerminalWindow(tty string) string {
	return "tell application \"Terminal\"\n  repeat with w in windows\n    repeat with t in tabs of w\n      if tty of t is \"" +
		quoted(tty) + "\" then\n        set selected of t to true\n        set frontmost of w to true\n      end if\n" +
		"    end repeat\n  end repeat\n  activate\nend tell\n"
}

// ---- the browser's titles -------------------------------------------------------------------------------------------

// A browser's layout names what it shows in its title, which the phone's header and the strip read
// (internal/gateway's client.js). The last field, id=N, is the panel's: the strip's clicks name it.

// narrowTitle says whether the list or a session shows: iroost|list|id=N, or iroost|view|KEY|STATE|id=N.
func narrowTitle(id string) string {
	return "iroost|#{?#{==:#{pane_id},#{@iroost_me}},list,view|#{@iroost_view}}|id=" + id
}

// wideTitle is a wide layout's: iroost|wide|KEY|STATE|id=N.
func wideTitle(id string) string { return "iroost|wide|#{@iroost_view}|id=" + id }

// ---- processes ------------------------------------------------------------------------------------------------------

type proc struct {
	pid, ppid int
	cmd       string
}

// parsePs reads `ps -axo pid=,ppid=,command=`.
func parsePs(out string) []proc {
	var ps []proc
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), f[0])), f[1]))
		ps = append(ps, proc{pid, ppid, rest})
	}
	return ps
}

var panelCommand = regexp.MustCompile(` _panel ([0-9]+)$`)

var layoutVerb = regexp.MustCompile(`^ (_panel|_quit|_viewer) ([0-9]+)( |$)`)

// ours reports whether cmd is a panel, a viewer or a quit of this install: self, the verb and a panel's ID, with
// self at the start of the command line or after a space. Another install's path never matches.
func ours(cmd, self string) (verb, id string, ok bool) {
	for i := 0; ; {
		j := strings.Index(cmd[i:], self)
		if j < 0 {
			return "", "", false
		}
		i += j
		if i == 0 || cmd[i-1] == ' ' {
			if m := layoutVerb.FindStringSubmatch(cmd[i+len(self):]); m != nil {
				return m[1], m[2], true
			}
		}
		i++
	}
}

// endsOurs is ours with nothing after the ID.
func endsOurs(cmd, self string) bool {
	verb, id, ok := ours(cmd, self)
	return ok && strings.HasSuffix(cmd, self+" "+verb+" "+id)
}

// ---- words and files ------------------------------------------------------------------------------------------------

var plain = regexp.MustCompile(`^[A-Za-z0-9_/.,:=@%+-]+$`)

// sh is s as one word for a shell.
func sh(s string) string {
	if plain.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// firstKey is the first session in the panel's last list (ID.cache: a header, then KEY<tab>TEXT items, NUL between)
// other than the skipped keys; empty when there is none.
func firstKey(cache string, skip []string) string {
	items := strings.Split(cache, "\x00")
	if len(items) < 2 {
		return ""
	}
next:
	for _, it := range items[1:] {
		key, _, _ := strings.Cut(it, "\t")
		if key == "" || strings.HasSuffix(key, "/") || strings.HasPrefix(key, "+") {
			continue
		}
		for _, s := range skip {
			if s == key {
				continue next
			}
		}
		return key
	}
	return ""
}

// stateOf is session name's state (work, wait or idle) in a machine's last rows; empty when it is not there.
func stateOf(raw, name string) string {
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Split(line, "\x1f")
		if f[0] == name && len(f) > 1 {
			return f[1]
		}
	}
	return ""
}

var (
	panelFileForm = regexp.MustCompile(`^([0-9]+)\..`)
	layoutName    = regexp.MustCompile(`^iroost-([0-9]+)$`)
)

// idIn is the panel's ID that form finds in name; empty when name has another shape.
func idIn(form *regexp.Regexp, name string) string {
	if m := form.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return ""
}

// panelFile is the ID of the panel a state file belongs to (ID.cache, ID.target, ...); empty for everything that
// must outlive a panel (pokemon/, pokemon-art/, remote/, seen/, unread/, keylock).
func panelFile(name string) string { return idIn(panelFileForm, name) }

// layoutID is the panel's ID in a layout's tmux session name, iroost-N; empty for any other name.
func layoutID(session string) string { return idIn(layoutName, session) }

// splitKey splits a row's key, PROFILE/SESSION.
func splitKey(key string) (prof, session string) {
	prof, session, _ = strings.Cut(key, "/")
	return prof, session
}

func itoa(n int) string { return strconv.Itoa(n) }

// arg is the i-th word after a command's name; empty when it was not given.
func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}
