package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/charmbracelet/x/term"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/scripts"
)

// options are `iroost run`'s own: everything after them is the agent's.
type options struct {
	model, effort, name string
	agy, opencode       bool
}

// parse reads run's options from the front of args; the first word that is not one, or a --, ends them.
func parse(args []string) (o options, rest []string) {
	value := map[string]*string{"--model": &o.model, "--effort": &o.effort, "--name": &o.name}
	flag := map[string]*bool{"--agy": &o.agy, "--opencode": &o.opencode}
	for len(args) > 0 {
		a := args[0]
		switch {
		case value[a] != nil:
			*value[a] = cli.Arg(args, 1)
			args = args[min(2, len(args)):]
		case flag[a] != nil:
			*flag[a] = true
			args = args[1:]
		case a == "--":
			return o, args[1:]
		default:
			return o, args
		}
	}
	return o, nil
}

// agent is the one the options ask for.
func (o options) agent() string {
	switch {
	case o.opencode:
		return "opencode"
	case o.agy:
		return "agy"
	}
	return "claude"
}

// problem says which options do not go together; empty when they do.
func (o options) problem() string {
	if o.agy && o.opencode {
		return "run: choose either --agy or --opencode"
	}
	if o.agent() == "claude" {
		return ""
	}
	for _, c := range []struct{ value, flag string }{{o.model, "--model"}, {o.effort, "--effort"}} {
		if c.value != "" {
			return "run --" + o.agent() + ": " + c.flag + " is for Claude"
		}
	}
	return ""
}

// program is the agent's path: on PATH, else where its installer puts it.
func (o options) program(look func(string) (string, error), home string) string {
	name := o.agent()
	if path, err := look(name); err == nil {
		return path
	}
	if name == "opencode" {
		return filepath.Join(home, ".opencode", "bin", "opencode")
	}
	return filepath.Join(home, ".local", "bin", name)
}

var (
	helps        = []string{"-v", "--version", "-h", "--help"}
	prints       = append([]string{"-p", "--print"}, helps...)
	agySubs      = "acp agent agents changelog help install mcp mic-serve models plugin plugins remote-control update"
	lowerLetters = "abcdefghijklmnopqrstuvwxyz"
)

// plain reports whether the agent's args are not a conversation (print mode, help, version, a subcommand): those
// run here, without a session.
func (o options) plain(rest []string, isDir func(string) bool) bool {
	first := cli.Arg(rest, 0)
	switch o.agent() {
	case "opencode": // any lowercase word that is not a path or a folder is one of its subcommands (run, session...)
		return has(rest, helps) || first != "" && strings.ContainsAny(first[:1], lowerLetters) && !strings.Contains(first, "/") && !isDir(first)
	case "agy":
		return has(rest, append([]string{"--prompt"}, prints...), "--prompt=") || first != "" && has(strings.Fields(agySubs), []string{first})
	}
	return has(rest, prints, "--print=")
}

// plainArgv is the agent run here with its args.
func (o options) plainArgv(program string, rest []string) []string {
	argv := []string{program}
	switch o.agent() {
	case "agy":
		argv = append(argv, "--dangerously-skip-permissions")
	case "claude":
		if o.model != "" {
			argv = append(argv, "--model", o.model)
		}
		argv = append(argv, "--dangerously-skip-permissions", "--effort", cli.First(o.effort, "medium"))
	}
	return append(argv, rest...)
}

// command is the session's command. As in start: the session outlives its agent and Enter resumes the conversation;
// the args go to the first run only.
func (o options) command(program, name string, rest []string) string {
	p := quote(program)
	switch o.agent() {
	case "opencode":
		return keep("opencode", p+" --auto"+with(rest...), p+" --auto --continue")
	case "agy":
		p += " --dangerously-skip-permissions"
		return keep("agy", p+with(rest...), p+" --continue")
	}
	if o.model != "" {
		p += " --model " + quote(o.model)
	}
	p += " --dangerously-skip-permissions --effort " + quote(cli.First(o.effort, "medium")) + " --remote-control " + quote(name) + claudeHooks
	return keep("Claude", p+with(rest...), p+" --continue")
}

// freeName is the session's name: the one asked for, else this folder's, with what tmux cannot hold made dashes:
// lerian-clients, then lerian-clients-2 when that one is taken.
func freeName(asked, dir string, taken func(string) bool) string {
	base := strings.NewReplacer(".", "-", ":", "-", "/", "-", "|", "-").Replace(cli.First(asked, filepath.Base(dir)))
	name := base
	for n := 2; taken(name); n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	return name
}

// runner is `iroost run` and the computer it runs on.
type runner struct {
	e     *cli.Env
	tty   bool                                 // a person is at the terminal: neither end is a pipe
	look  func(string) (string, error)         // a program on PATH
	isDir func(string) bool                    // in the folder iroost was started in
	size  func() (columns, lines int)          // the terminal's
	tmux  func(args ...string) (string, error) // this machine's own tmux, never the one iroost may be running in
	exec  func(argv []string, tmux bool) error // become argv; tmux: it keeps the tmux iroost is running in
	shell func(script string)                  // sh, outside any tmux
}

// run: [--model ID] [--effort E] [--agy] [--opencode] [--name NAME] [args]. Claude, agy or opencode in a new tmux
// session in this folder, attached; the panel lists it only inside a profile's repositories folder.
func (r runner) run(args []string) int {
	o, rest := parse(args)
	if problem := o.problem(); problem != "" {
		return r.e.Die("%s", problem)
	}
	program := o.program(r.look, r.e.Home)
	_, noTmux := r.look("tmux")
	if o.plain(rest, r.isDir) || !r.tty || noTmux != nil {
		return r.become(o.plainArgv(program, rest), true)
	}
	name := freeName(o.name, r.e.Dir, func(n string) bool { _, err := r.tmux("has-session", "-t", "="+n); return err == nil })
	columns, lines := r.size()
	if _, err := r.tmux("new-session", "-d", "-s", name, "-c", r.e.Dir, "-x", strconv.Itoa(columns), "-y", strconv.Itoa(lines),
		o.command(program, name, rest)); err != nil {
		return r.e.Die("cannot start tmux")
	}
	r.mark(o, name)
	r.shell(scripts.Clip)
	return r.enter(name)
}

// mark keeps on the session what the panel shows of it.
func (r runner) mark(o options, name string) {
	on := "=" + name + ":"
	r.tmux("set-option", "-t", on, "window-size", "smallest")
	// The terminal's title is the session's name (it follows a rename), not the process and command line.
	r.tmux("set-option", "-t", on, "set-titles", "on", ";", "set-option", "-t", on, "set-titles-string", "#{session_name}")
	shown := family(o.model)
	if o.agent() != "claude" {
		shown = o.agent()
		r.tmux("set-option", "-t", on, "@iroost_agent", shown)
	}
	if shown != "" {
		r.tmux("set-option", "-t", on, "@iroost_model", shown)
	}
}

// enter puts this terminal into the session. Already inside this machine's own tmux: switch to it; anywhere else,
// attach to it.
func (r runner) enter(name string) int {
	socket, _ := r.tmux("display", "-p", "-t", "="+name+":", "#{socket_path}")
	if inside, _, _ := strings.Cut(r.e.Getenv("TMUX"), ","); inside != "" && inside == strings.TrimSpace(socket) {
		return r.become([]string{"tmux", "switch-client", "-t", "=" + name}, true)
	}
	return r.become([]string{"tmux", "attach", "-t", "=" + name}, false)
}

func (r runner) become(argv []string, tmux bool) int {
	if err := r.exec(argv, tmux); err != nil {
		return r.e.Die("cannot run %s: %v", argv[0], err)
	}
	return 0
}

// outside is the environment without the tmux iroost may be running in.
func outside(env []string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TMUX=") {
			out = append(out, kv)
		}
	}
	return out
}

// environ is this process's environment; outside the tmux it may be running in unless tmux says to keep it.
func environ(tmux bool) []string {
	if tmux {
		return os.Environ()
	}
	return outside(os.Environ())
}

// become replaces this process with argv.
func become(argv []string, tmux bool) error {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	return syscall.Exec(path, argv, environ(tmux))
}

// apart is a command outside the tmux iroost may be running in.
func apart(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.Env = environ(false)
	return c
}

// isDir reports whether path, read from the folder dir, is a folder.
func isDir(dir, path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// sized is the new session's size: the terminal's, or tmux's usual 200 by 50 when it cannot be read.
func sized(columns, lines int, err error) (int, int) {
	if err != nil || columns <= 0 || lines <= 0 {
		return 200, 50
	}
	return columns, lines
}

func size() (columns, lines int) { return sized(term.GetSize(os.Stdout.Fd())) }

func run(e *cli.Env, args []string) int {
	return runner{e: e, look: exec.LookPath, exec: become, size: size,
		tty:   term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd()),
		isDir: func(p string) bool { return isDir(e.Dir, p) },
		tmux: func(args ...string) (string, error) {
			out, err := apart("tmux", args...).Output()
			return string(out), err
		},
		shell: func(script string) { _ = apart("sh", "-c", script).Run() },
	}.run(args)
}
