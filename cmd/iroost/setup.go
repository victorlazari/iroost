package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/machine"
	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/internal/profilecmd"
	"github.com/victorlazari/iroost/internal/setup"
	"github.com/victorlazari/iroost/scripts"
)

type setupProfiles struct{ e *cli.Env }

func (s setupProfiles) Name(name string) (clean, why string, exists bool) {
	clean = profile.CleanName(name)
	prob := profile.NameProblem(s.e.Paths.Profiles, clean)
	if prob == "" {
		return clean, "", false
	}
	if _, err := os.Lstat(filepath.Join(s.e.Paths.Profiles, clean+".conf")); err == nil {
		return clean, "", true
	}
	return clean, prob, false
}

func (s setupProfiles) Test(ctx context.Context, p profile.Profile) setup.TestResult {
	r := profilecmd.Test(ctx, s.e, p)
	lines := make([]setup.TestLine, len(r.Lines))
	for i, l := range r.Lines {
		lines[i] = setup.TestLine{Name: l.Key, Missing: l.Missing}
	}
	return setup.TestResult{Reached: r.Reached, UnknownHost: r.UnknownHost, Why: r.Err, Lines: lines}
}

func (s setupProfiles) Save(p profile.Profile) error {
	p.Root = cli.First(p.Root, p.Repos)
	p.Only = cli.First(p.Only, p.Repos)
	if p.Claude == "" || p.Agy == "" || p.Opencode == "" {
		out, err := machine.Host{Home: s.e.Home}.Run(context.Background(), p, scripts.FindAgents)
		if err == nil {
			found := map[string]string{}
			for _, l := range strings.Split(out, "\n") {
				k, v, _ := strings.Cut(l, "=")
				found[k] = v
			}
			p.Claude = cli.First(p.Claude, found["claude"])
			p.Agy = cli.First(p.Agy, found["agy"])
			p.Opencode = cli.First(p.Opencode, found["opencode"])
		}
	}
	p.Claude = cli.First(p.Claude, "claude")
	return profilecmd.Save(s.e, p)
}

func (s setupProfiles) Sessions(ctx context.Context, p profile.Profile) (int, error) {
	out, err := machine.Host{Home: s.e.Home}.Run(ctx, p, scripts.Scan(), cli.First(p.Only, p.Repos))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(l) != "" {
			count++
		}
	}
	return count, nil
}
