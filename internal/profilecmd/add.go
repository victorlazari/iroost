package profilecmd

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// Save writes a new profile's file, readable by its owner only.
func Save(e *cli.Env, p profile.Profile) error {
	return profile.Save(e.Paths.Profiles, p.Name, p.Text(today()))
}

// flags reads `profile add NAME ...` into a profile; force: save it even when its test fails.
func flags(args []string) (p profile.Profile, force bool, err error) {
	p.Name = args[0]
	value := map[string]*string{"--ssh": &p.Host, "--key": &p.Key, "--port": &p.Port, "--repos": &p.Repos, "--claude": &p.Claude,
		"--agy": &p.Agy, "--opencode": &p.Opencode}
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--local":
			p.Type = profile.Local
		case a == "--force":
			force = true
		case value[a] != nil:
			if a == "--ssh" {
				p.Type = profile.SSH
			}
			i++
			*value[a] = word(args, i)
		case a == "--root" || a == "--only":
			return p, false, fmt.Errorf("profile add: --root and --only are gone: a profile opens and lists sessions inside --repos")
		default:
			return p, false, fmt.Errorf("profile add: unknown option %s", a)
		}
	}
	return p, force, nil
}

var unfit = regexp.MustCompile(`[^a-z0-9-]`)

// guided asks for everything, one answer a line. Enter takes the suggestion in [brackets].
func (c cmd) guided() (p profile.Profile, err error) {
	c.say("New iroost profile")
	c.say("  A profile is one machine whose sessions the panel lists.")
	host, _, _ := strings.Cut(c.hostname(), ".")
	suggested := unfit.ReplaceAllString(strings.ToLower(host), "-")
	if profile.NameProblem(c.e.Paths.Profiles, suggested) != "" {
		suggested = ""
	}
	if p.Name, err = c.name(func() (string, error) {
		return c.suggest("  Profile name", suggested, "macbook-pro-lazari")
	}, ""); err != nil {
		return p, err
	}
	c.say("  Target: 1) this computer   2) another machine over SSH")
	target, err := c.suggest("  Choose 1 or 2", "1", "")
	if err != nil {
		return p, err
	}
	p.Type = profile.Local
	guess := profile.GuessRepos(c.e.Home)
	if target == "2" {
		p.Type, guess = profile.SSH, "" // the usual folders of this computer say nothing about another
		for _, q := range []struct {
			prompt string
			into   *string
		}{{"  SSH user@host: ", &p.Host}, {"  SSH key file (empty: your SSH defaults): ", &p.Key}, {"  SSH port (empty: 22): ", &p.Port}} {
			if *q.into, err = c.ask(q.prompt); err != nil {
				return p, err
			}
		}
	}
	for p.Repos == "" {
		if p.Repos, err = c.suggest("  Folder with your repositories", guess, "~/Github/my-repositories"); err != nil {
			return p, err
		}
	}
	return p, nil
}

// suggest asks with a suggestion that Enter takes; with none, with an example.
func (c cmd) suggest(question, suggestion, example string) (string, error) {
	if suggestion == "" {
		return c.ask(question + " (e.g. " + example + "): ")
	}
	answer, err := c.ask(question + " [" + suggestion + "]: ")
	if answer == "" {
		answer = suggestion
	}
	return answer, err
}

// problem says why p cannot be a profile; empty when it can. The key file is read on this computer.
func problem(p profile.Profile) string {
	switch {
	case p.Type != profile.Local && p.Type != profile.SSH:
		return "profile add: choose --local or --ssh USER@HOST"
	case p.Type == profile.SSH && p.Host == "":
		return "profile add: --ssh needs USER@HOST"
	case p.Repos == "":
		return "profile add: --repos PATH is required"
	case p.Key != "" && !readable(p.Key):
		return "SSH key not readable: " + p.Key
	}
	return ""
}

// add makes a profile: guided with no arguments, else from its flags. The profile is tested before it is saved: a
// typo leaves nothing behind, so the same command, corrected, never finds that the name "exists".
func (c cmd) add(args []string) int {
	var p profile.Profile
	var force bool
	var err error
	if len(args) == 0 {
		p, err = c.guided()
		if err != nil {
			return c.e.Die("profile add: %v", err)
		}
	} else {
		if p, force, err = flags(args); err != nil {
			return c.e.Die("%v", err)
		}
		var why string
		if p.Name, why = c.clean(p.Name); why != "" {
			return c.e.Die("%s", why)
		}
	}
	p.Key = c.home(p.Key)
	if why := problem(p); why != "" {
		return c.e.Die("%s", why)
	}
	p.Only = p.Repos
	// Paths to claude, agy and opencode that work without a login shell: tmux starts them with a bare PATH.
	if p.Claude == "" || p.Agy == "" || p.Opencode == "" {
		found, reached := c.agents(p)
		p.Claude, p.Agy, p.Opencode = or(p.Claude, found["claude"]), or(p.Agy, found["agy"]), or(p.Opencode, found["opencode"])
		if reached && p.Claude == "" && !force {
			return c.e.Die("Claude Code not found on that machine (install it there, or pass --claude PATH)")
		}
		p.Claude = or(p.Claude, "claude") // not reached: the test below says why
	}
	failed := c.report(p)
	if failed != 0 && !force {
		return c.e.Die("profile %s was not saved: fix what is missing above and run it again (--force saves it anyway)", p.Name)
	}
	if err := profile.Save(c.e.Paths.Profiles, p.Name, p.Text(c.today())); err != nil {
		return c.e.Die("profile add: cannot write %s: %v", c.path(p.Name), err)
	}
	if failed != 0 {
		c.say("saved %s anyway (--force): its test did not pass", c.path(p.Name))
		return failed
	}
	c.say("saved %s", c.path(p.Name))
	return 0
}

func today() string { return time.Now().Format("2006-01-02") }
