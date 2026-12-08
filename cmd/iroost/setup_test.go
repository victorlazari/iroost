package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorlazari/iroost/internal/cli"
	"github.com/victorlazari/iroost/internal/profile"
)

func TestSetupProfilesNameTestSaveAndSessions(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	repos := filepath.Join(home, "repos")
	cfg := filepath.Join(home, ".config", "iroost")
	for _, d := range []string{bin, repos, filepath.Join(repos, "app"), cfg, filepath.Join(cfg, "profiles")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"tmux": "#!/bin/sh\n" +
			"if [ \"$1\" = list-sessions ]; then\n" +
			"  printf 'one|1|100||opus|" + repos + "/app|claude|task\\n'\n" +
			"  exit 0\n" +
			"fi\n" +
			"exit 0\n",
		"claude": "#!/bin/sh\nexit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	t.Setenv("HOME", home)

	e := &cli.Env{
		Home:  home,
		Paths: profile.Paths{Config: cfg, Profiles: filepath.Join(cfg, "profiles"), State: filepath.Join(home, ".cache", "iroost")},
	}
	sp := setupProfiles{e: e}

	if clean, why, exists := sp.Name("my_mac"); clean != "my-mac" || why != "" || exists {
		t.Fatalf("clean name: got (%q, %q, %v)", clean, why, exists)
	}
	if _, why, exists := sp.Name("Bad Name!"); why == "" || exists {
		t.Fatalf("invalid name: got (%q, %v)", why, exists)
	}

	p := profile.Profile{Name: "my-mac", Type: profile.Local, Repos: repos}
	res := sp.Test(context.Background(), p)
	if !res.Reached || res.UnknownHost {
		t.Fatalf("test failed: %+v", res)
	}
	for _, l := range res.Lines {
		if l.Missing && (l.Name == "tmux" || l.Name == "claude" || l.Name == "repos") {
			t.Fatalf("unexpected missing line: %+v", l)
		}
	}

	if err := sp.Save(p); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, why, exists := sp.Name("my-mac"); why != "" || !exists {
		t.Fatalf("saved name should report exists without format error: why=%q exists=%v", why, exists)
	}
	saved, err := profile.Load(e.Paths.Profiles, "my-mac", home)
	if err != nil || !strings.HasSuffix(saved.Claude, "/claude") {
		t.Fatalf("loaded saved profile: %+v err=%v", saved, err)
	}

	n, err := sp.Sessions(context.Background(), saved)
	if err != nil || n != 1 {
		t.Fatalf("sessions = %d, err = %v; want 1", n, err)
	}
}
