package profilecmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

const help = `iroost profile list
iroost profile show NAME
iroost profile add                                   guided: asks for everything
iroost profile add NAME --local --repos PATH [--claude PATH] [--agy PATH] [--opencode PATH]
iroost profile add NAME --ssh USER@HOST --repos PATH [--key FILE] [--port N] [--claude PATH] [--agy PATH] [--opencode PATH]
iroost profile edit NAME                             the same questions, each showing its current value
iroost profile test NAME                             reach it, find tmux, claude, agy and opencode, check the folders
iroost profile remove NAME

NAME: lowercase letters, digits and dashes (oracle-server, macbook-pro-lazari); a _ becomes a dash.
--repos: the folder holding your repositories. A profile opens and lists only the sessions inside --repos, so two
         profiles can share one machine, one folder each, without listing the same sessions twice.
--agy, --opencode: optional; without them, add looks for agy and opencode there and the profile works without them.
--force: add tests a profile before it saves it, and saves nothing when the test fails; --force saves it anyway.
Paths may start with ~, read on the profile's machine.
`

// cmd is one `iroost profile` and what it reads from the computer.
type cmd struct {
	e        *cli.Env
	today    func() string // 2026-12-06
	hostname func() string
	in       *bufio.Reader // the answers, read a line at a time
}

// Verbs are this package's commands.
func Verbs() map[string]cli.Verb {
	return map[string]cli.Verb{"profile": func(e *cli.Env, args []string) int {
		host := func() string { h, _ := os.Hostname(); return h }
		return cmd{e: e, today: today, hostname: host}.profile(args)
	}}
}

func word(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func (c cmd) profile(args []string) int {
	c.in = bufio.NewReader(c.e.Stdin)
	subs := map[string]func([]string) int{"": c.list, "list": c.list, "ls": c.list, "show": c.show, "add": c.add, "edit": c.edit,
		"test": c.test, "remove": c.remove, "rm": c.remove}
	sub, ok := subs[word(args, 0)]
	if !ok {
		fmt.Fprint(c.e.Stdout, help)
		return 0
	}
	return sub(args[min(1, len(args)):])
}

func (c cmd) say(format string, a ...any) { fmt.Fprintf(c.e.Stdout, format+"\n", a...) }

func (c cmd) load(name string) (profile.Profile, error) {
	return profile.Load(c.e.Paths.Profiles, name, c.e.Home)
}

func (c cmd) path(name string) string { return filepath.Join(c.e.Paths.Profiles, name+".conf") }

func (c cmd) list([]string) int {
	names := profile.Names(c.e.Paths.Profiles, profile.LoadLayout(c.e.Paths.Layout()))
	for _, name := range names {
		p, err := c.load(name)
		if err != nil {
			c.e.Die("%v", err)
			continue
		}
		line := p.Name + "  " + string(p.Type)
		for _, part := range []string{p.Host, "repos=" + p.Repos, onlyPart(p.Only)} {
			if part != "" {
				line += "  " + part
			}
		}
		c.say("%s", line)
	}
	if len(names) == 0 {
		c.say("no profiles yet: iroost profile add")
	}
	return 0
}

func onlyPart(only string) string {
	if only == "" {
		return ""
	}
	return "only=" + only
}

func (c cmd) show(args []string) int {
	if _, err := c.load(word(args, 0)); err != nil {
		return c.e.Die("%v", err)
	}
	c.say("# %s", c.path(args[0]))
	text, _ := os.ReadFile(c.path(args[0]))
	for _, l := range strings.Split(strings.TrimRight(string(text), "\n"), "\n") {
		if !strings.HasPrefix(l, "#") {
			c.say("%s", l)
		}
	}
	return 0
}

func (c cmd) remove(args []string) int {
	name := word(args, 0)
	if !fileName.MatchString(name) || os.Remove(c.path(name)) != nil {
		return c.e.Die("no profile '%s'", name)
	}
	c.say("removed %s", name)
	return 0
}

// A profile's name is a file's name in the profiles folder, never a path out of it.
var fileName = regexp.MustCompile(`^[^/]+$`)

func (c cmd) test(args []string) int {
	p, err := c.load(word(args, 0))
	if err != nil {
		return c.e.Die("%v", err)
	}
	return c.report(p)
}

// report tests the profile, prints what it found, and returns the exit code that says whether all is there.
func (c cmd) report(p profile.Profile) int {
	r := Test(context.Background(), c.e, p)
	r.Print(c.e.Stdout)
	if r.OK() {
		return 0
	}
	return 1
}

var errNoAnswer = errors.New("no answer")

// ask shows prompt, also when the answers are piped in, and reads one line; the end of the input stops the questions.
func (c cmd) ask(prompt string) (string, error) {
	fmt.Fprint(c.e.Stderr, prompt)
	line, err := c.in.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(c.e.Stderr)
		return "", errNoAnswer
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// name asks until the answer can name a profile: ask gives one answer; keep is a name that may exist (the one
// being edited).
func (c cmd) name(ask func() (string, error), keep string) (string, error) {
	for {
		answer, err := ask()
		if err != nil {
			return "", err
		}
		name, why := c.clean(answer)
		if why == "" || name == keep && strings.Contains(why, "exists") {
			return name, nil
		}
		c.say("  %s", why)
	}
}

// clean is the name to use for the one asked for (said when it differs), and what is wrong with it.
func (c cmd) clean(asked string) (name, why string) {
	name = profile.CleanName(asked)
	if name != asked {
		c.say("  using %s", name)
	}
	return name, profile.NameProblem(c.e.Paths.Profiles, name)
}

// agents finds claude, agy and opencode on the profile's machine, one round trip; reached is false when the
// machine did not answer.
func (c cmd) agents(p profile.Profile) (found map[string]string, reached bool) {
	out, err := machine.Host{Home: c.e.Home}.Run(context.Background(), p, scripts.FindAgents)
	found = map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(l, "=")
		found[k] = v
	}
	return found, err == nil
}

// home expands a leading ~ on this computer (a key file is here, whatever the machine).
func (c cmd) home(path string) string {
	if strings.HasPrefix(path, "~") {
		return c.e.Home + path[1:]
	}
	return path
}

func readable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	f.Close()
	return true
}
