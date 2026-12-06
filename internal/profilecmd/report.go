// Package profilecmd is `iroost profile`: list, show, add, edit, test and remove the profiles, one machine each,
// whose sessions the panel lists. The files are the person's (~/.config/iroost/profiles): hosts and key paths.
package profilecmd

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/victorlazari/iroost/internal/check"
	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// Line is one thing a test looked for on the machine.
type Line struct {
	Key, Value string
	Missing    bool // required, and not there
}

// Report is what a test of a profile found.
type Report struct {
	Profile     profile.Profile
	Reached     bool   // the machine answered
	UnknownHost bool   // it did not because this computer has never accepted its host key
	Err         string // what was said when it did not answer
	Lines       []Line // reach, tmux, claude, agy, opencode, repos, root
}

// OK reports whether the machine answered and has everything a session needs.
func (r Report) OK() bool {
	for _, l := range r.Lines {
		if l.Missing {
			return false
		}
	}
	return r.Reached
}

func or(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// Test reaches the profile's machine and looks for tmux, the agents and the folders.
func Test(ctx context.Context, e *cli.Env, p profile.Profile) Report {
	r := Report{Profile: p}
	out, errs, err := machine.Host{Home: e.Home}.Both(ctx, p, scripts.Exp+scripts.ProfileTest,
		or(p.Claude, "claude"), or(p.Repos, "~"), or(p.Root, p.Repos, "~"), or(p.Opencode, "opencode"), or(p.Agy, "agy"))
	if err != nil {
		r.UnknownHost = machine.UnknownHost(errs)
		r.Err = strings.TrimSpace(out + errs)
		return r
	}
	r.Reached = true
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		k, v, _ := strings.Cut(l, "=")
		r.Lines = append(r.Lines, Line{Key: k, Value: v, Missing: strings.Contains(l, "missing")})
	}
	return r
}

// FirstContact is the command a person runs once, answering yes, so this computer knows the machine's host key.
func FirstContact(p profile.Profile) string {
	s := "ssh"
	if p.Port != "" {
		s += " -p " + p.Port
	}
	if p.Key != "" {
		s += " -i " + p.Key
	}
	return s + " " + p.Host
}

// title is "mac (local)" or "srv (ssh user@host)".
func title(p profile.Profile) string {
	return fmt.Sprintf("%s (%s)", p.Name, strings.TrimSpace(string(p.Type)+" "+p.Host))
}

// Print writes the report as `iroost profile test` shows it.
func (r Report) Print(w io.Writer) {
	p := r.Profile
	only := ""
	if p.Only != "" {
		only = ", only sessions in " + p.Only
	}
	fmt.Fprintf(w, "profile %s%s\n", title(p), only)
	switch {
	case r.UnknownHost:
		fmt.Fprintf(w, "  this computer has not met %s yet: it does not know that machine's host key, so it will not connect by itself.\n"+
			"  Run this once and answer yes:  %s\n  Or run iroost setup, which shows the machine's fingerprint and asks.\n", p.Host, FirstContact(p))
	case !r.Reached:
		fmt.Fprintf(w, "  cannot reach it: %s\n", r.Err)
	}
	for _, l := range r.Lines {
		fmt.Fprintf(w, "  %s: %s\n", l.Key, l.Value)
	}
	if r.Reached && !r.OK() {
		fmt.Fprintln(w, "  fix the missing items above (tmux and Claude Code must be installed there)")
	}
}

// results is the report as doctor's lines.
func (r Report) results() []check.Result {
	p := r.Profile
	switch {
	case r.UnknownHost:
		return []check.Result{{Status: check.Problem, Text: title(p) + ": this computer has not met " + p.Host + " yet",
			Hint: "run once and answer yes: " + FirstContact(p) + " (or run iroost setup)"}}
	case !r.Reached:
		return []check.Result{{Status: check.Problem, Text: title(p) + ": cannot reach it: " + r.Err}}
	}
	out := []check.Result{{Status: check.OK, Text: title(p)}}
	for _, l := range r.Lines[1:] { // the first says it was reached
		res := check.Result{Status: check.OK, Text: p.Name + " " + l.Key + ": " + l.Value}
		switch {
		case l.Missing:
			res.Status, res.Hint = check.Problem, "tmux and Claude Code must be installed there"
		case strings.HasPrefix(l.Value, "not installed"):
			res.Status = check.Info
		}
		out = append(out, res)
	}
	return out
}

// Checks is doctor's "profiles" section: every profile, tested.
func Checks(e *cli.Env) []check.Result {
	names := profile.Names(e.Paths.Profiles, profile.LoadLayout(e.Paths.Layout()))
	if len(names) == 0 {
		return []check.Result{{Status: check.Problem, Text: "no profiles yet", Hint: "iroost setup"}}
	}
	var out []check.Result
	for _, name := range names {
		p, err := profile.Load(e.Paths.Profiles, name, e.Home)
		if err != nil {
			out = append(out, check.Result{Status: check.Problem, Text: name + ": " + err.Error()})
			continue
		}
		out = append(out, Test(context.Background(), e, p).results()...)
	}
	return out
}
