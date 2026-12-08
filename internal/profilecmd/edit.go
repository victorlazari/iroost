package profilecmd

import (
	"os"
	"strings"

	"github.com/victorlazari/iroost/internal/alert"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

// keep asks for a value, showing the one it has: Enter keeps it, - empties it, anything else replaces it.
func (c cmd) keep(prompt string, value *string) error {
	answer, err := c.ask(prompt + "[" + *value + "] ")
	switch answer {
	case "":
	case "-":
		*value = ""
	default:
		*value = answer
	}
	return err
}

// until asks, again and again, until ok says the value can stand.
func (c cmd) until(prompt string, value *string, ok func() bool) error {
	for {
		if err := c.keep(prompt, value); err != nil || ok() {
			return err
		}
	}
}

// was says what the profile listed and opened before its edit narrowed it to its repositories folder; empty when
// it already did exactly that.
func was(old profile.Profile, repos string) string {
	var parts []string
	switch old.Only {
	case "":
		parts = append(parts, "every session on the machine")
	case repos:
	default:
		parts = append(parts, "sessions inside "+old.Only)
	}
	if old.Root != "" && old.Root != repos && old.Root != old.Only {
		parts = append(parts, "new ones opening in "+old.Root)
	}
	if len(parts) == 2 {
		return parts[0] + ", " + parts[1]
	}
	return cli.First(parts...)
}

// answers asks edit's questions into p, each showing its current value.
func (c cmd) answers(p *profile.Profile) error {
	old := p.Name
	name, err := c.name(func() (string, error) {
		asked := old
		err := c.keep("  Profile name: ", &asked)
		return asked, err
	}, old)
	if err != nil {
		return err
	}
	p.Name = name
	filled := func(v *string) func() bool { return func() bool { return *v != "" } }
	if p.Type == profile.SSH {
		if err := c.until("  SSH user@host: ", &p.Host, filled(&p.Host)); err != nil {
			return err
		}
		if err := c.until("  SSH key file (empty: your SSH defaults): ", &p.Key, func() bool {
			p.Key = c.home(p.Key)
			if p.Key == "" || readable(p.Key) {
				return true
			}
			c.say("  SSH key not readable: %s", p.Key)
			return false
		}); err != nil {
			return err
		}
		if err := c.keep("  SSH port (empty: 22): ", &p.Port); err != nil {
			return err
		}
	}
	return c.until("  Folder with your repositories: ", &p.Repos, filled(&p.Repos))
}

// edit asks the name, an SSH profile's host, key and port, then the repositories folder. root= and only= become
// the repositories folder, as for a new profile (said when that narrows what it listed); claude= and any other line
// stay; a missing agy= or opencode= is looked up as add does. A new name writes the new file, then removes the old
// one and moves the panel's state to it.
func (c cmd) edit(args []string) int {
	old, err := c.load(cli.Arg(args, 0))
	if err != nil {
		return c.e.Die("%v", err)
	}
	c.say("Edit profile %s (Enter keeps a value)", old.Name)
	p := old
	if err := c.answers(&p); err != nil {
		return c.e.Die("profile edit: %v", err)
	}
	before, _ := os.ReadFile(c.path(old.Name))
	found := map[string]string{}
	if text := "\n" + string(before); !strings.Contains(text, "\nagy=") || !strings.Contains(text, "\nopencode=") {
		found, _ = c.agents(p)
	}
	if profile.Save(c.e.Paths.Profiles, p.Name, p.Edited(string(before), c.today(), found["agy"], found["opencode"])) != nil {
		return c.e.Die("profile edit: cannot write %s", c.path(p.Name))
	}
	if p.Name != old.Name {
		_ = os.Remove(c.path(old.Name))
		// The panel follows the new name: a viewer on OLD/session moves to NEW/session, unread marks are kept.
		alert.Store{Dir: c.e.Paths.State}.Rename(old.Name, p.Name)
	}
	c.say("saved %s", c.path(p.Name))
	if w := was(old, p.Repos); w != "" {
		c.say("  now lists and opens only sessions inside %s (was: %s)", p.Repos, w)
	}
	p.Root, p.Only = p.Repos, p.Repos
	return c.report(p)
}
